package steam

import (
	"bufio"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultTrailerWidth  = 980
	defaultTrailerHeight = 620
	minTrailerWidth      = 420
	maxTrailerWidth      = 3840
	minTrailerHeight     = 280
	maxTrailerHeight     = 2160
)

// LocalTrailerServer serves a lightweight localhost-only HTML5 HLS/MP4 video player
// and CORS-free proxy strictly for Steam trailer streams (*.steamstatic.com).
type LocalTrailerServer struct {
	mu          sync.Mutex
	baseURL     string
	client      *http.Client
	winW        int
	winH        int
	onSizeSaved func(w, h int)
}

var defaultTrailerServer = &LocalTrailerServer{
	client: &http.Client{Timeout: 30 * time.Second},
	winW:   defaultTrailerWidth,
	winH:   defaultTrailerHeight,
}

func validTrailerSize(w, h int) bool {
	return w >= minTrailerWidth && w <= maxTrailerWidth && h >= minTrailerHeight && h <= maxTrailerHeight
}

// ConfigureTrailerWindowSize sets the initial trailer window size and an optional persistence callback
// invoked whenever the user resizes or closes the trailer popup window.
func ConfigureTrailerWindowSize(w, h int, onSaved func(w, h int)) {
	defaultTrailerServer.mu.Lock()
	defer defaultTrailerServer.mu.Unlock()
	if validTrailerSize(w, h) {
		defaultTrailerServer.winW = w
		defaultTrailerServer.winH = h
	}
	defaultTrailerServer.onSizeSaved = onSaved
}

// TrailerWindowSize returns the last remembered trailer popup dimensions (default 980x620).
func TrailerWindowSize() (int, int) {
	defaultTrailerServer.mu.Lock()
	defer defaultTrailerServer.mu.Unlock()
	w, h := defaultTrailerServer.winW, defaultTrailerServer.winH
	if !validTrailerSize(w, h) {
		return defaultTrailerWidth, defaultTrailerHeight
	}
	return w, h
}

// PlayerURL starts the local trailer server if needed and returns a localhost URL
// that immediately plays the given Steam movie in the user's browser.
func PlayerURL(m MovieItem, gameTitle, storeURL string) (string, error) {
	base, err := defaultTrailerServer.ensureStarted()
	if err != nil {
		return "", err
	}
	q := url.Values{}
	if m.HLSURL != "" {
		q.Set("hls", m.HLSURL)
	}
	if m.MP4URL != "" {
		q.Set("mp4", m.MP4URL)
	}
	title := gameTitle
	if m.Name != "" {
		title = gameTitle + " - " + m.Name
	}
	q.Set("title", title)
	if storeURL != "" {
		q.Set("store", storeURL)
	}
	return base + "/player?" + q.Encode(), nil
}

func (s *LocalTrailerServer) ensureStarted() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.baseURL != "" {
		return s.baseURL, nil
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	s.baseURL = "http://" + ln.Addr().String()

	mux := http.NewServeMux()
	mux.HandleFunc("/player", s.handlePlayer)
	mux.HandleFunc("/hls", s.handleHLSProxy)
	mux.HandleFunc("/download", s.handleDownload)
	mux.HandleFunc("/window-size", s.handleWindowSize)

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()

	return s.baseURL, nil
}

func isAllowedSteamMediaURL(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, false
	}
	host := strings.ToLower(u.Hostname())
	if host == "steamstatic.com" || strings.HasSuffix(host, ".steamstatic.com") {
		return u, true
	}
	return nil, false
}

func (s *LocalTrailerServer) handleHLSProxy(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("url")
	u, ok := isAllowedSteamMediaURL(target)
	if !ok {
		http.Error(w, "forbidden media host", http.StatusForbidden)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.Header.Set("User-Agent", "SteamSaleChecker/0.1")

	resp, err := s.client.Do(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	ct := resp.Header.Get("Content-Type")
	isPlaylist := strings.Contains(strings.ToLower(u.Path), ".m3u8") ||
		strings.Contains(strings.ToLower(ct), "mpegurl")

	w.Header().Set("Access-Control-Allow-Origin", "*")

	if !isPlaylist {
		if ct != "" {
			w.Header().Set("Content-Type", ct)
		}
		w.WriteHeader(resp.StatusCode)
		_, _ = io.Copy(w, resp.Body)
		return
	}

	// Rewrite relative URLs inside .m3u8 manifests to route back through /hls.
	w.Header().Set("Content-Type", "application/vnd.apple.mpegurl")
	w.WriteHeader(resp.StatusCode)

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			_, _ = io.WriteString(w, "\n")
			continue
		}
		if strings.HasPrefix(trimmed, "#") {
			// Rewrite URI="..." attributes inside tags like #EXT-X-MEDIA or #EXT-X-MAP
			rewritten := rewriteM3U8TagURI(line, u)
			_, _ = io.WriteString(w, rewritten+"\n")
			continue
		}
		resolved := resolveRelativeURL(u, trimmed)
		_, _ = io.WriteString(w, "/hls?url="+url.QueryEscape(resolved)+"\n")
	}
}

func rewriteM3U8TagURI(line string, base *url.URL) string {
	idx := strings.Index(line, `URI="`)
	if idx < 0 {
		return line
	}
	start := idx + len(`URI="`)
	end := strings.Index(line[start:], `"`)
	if end < 0 {
		return line
	}
	orig := line[start : start+end]
	resolved := resolveRelativeURL(base, orig)
	proxied := "/hls?url=" + url.QueryEscape(resolved)
	return line[:start] + proxied + line[start+end:]
}

func resolveRelativeURL(base *url.URL, ref string) string {
	r, err := url.Parse(ref)
	if err != nil {
		return ref
	}
	return base.ResolveReference(r).String()
}

func (s *LocalTrailerServer) handleWindowSize(w http.ResponseWriter, r *http.Request) {
	rawW := r.URL.Query().Get("w")
	rawH := r.URL.Query().Get("h")
	nw, errW := strconv.Atoi(rawW)
	nh, errH := strconv.Atoi(rawH)
	if errW != nil || errH != nil || !validTrailerSize(nw, nh) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	changed := s.winW != nw || s.winH != nh
	s.winW = nw
	s.winH = nh
	cb := s.onSizeSaved
	s.mu.Unlock()

	if changed && cb != nil {
		go cb(nw, nh)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *LocalTrailerServer) handleDownload(w http.ResponseWriter, r *http.Request) {
	hlsRaw := r.URL.Query().Get("hls")
	mp4Raw := r.URL.Query().Get("mp4")
	name := r.URL.Query().Get("name")
	fileName := SanitizeTrailerFilename(name, "")

	var allowedMP4, allowedHLS string
	if mp4Raw != "" {
		if u, ok := isAllowedSteamMediaURL(mp4Raw); ok {
			allowedMP4 = u.String()
		}
	}
	if hlsRaw != "" {
		if u, ok := isAllowedSteamMediaURL(hlsRaw); ok {
			allowedHLS = u.String()
		}
	}
	if allowedMP4 == "" && allowedHLS == "" {
		http.Error(w, "保存可能な動画URLが見つかりませんでした", http.StatusBadRequest)
		return
	}

	disposition := fmt.Sprintf(`attachment; filename="steam_trailer.mp4"; filename*=UTF-8''%s`, url.PathEscape(fileName))

	// Fast path: stream direct MP4 without buffering to disk.
	if allowedMP4 != "" {
		req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, allowedMP4, nil)
		if err == nil {
			req.Header.Set("User-Agent", "SteamSaleChecker/0.1")
			cli := &http.Client{Timeout: 5 * time.Minute}
			resp, err := cli.Do(req)
			if err == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					w.Header().Set("Content-Type", "video/mp4")
					w.Header().Set("Content-Disposition", disposition)
					if cl := resp.Header.Get("Content-Length"); cl != "" {
						w.Header().Set("Content-Length", cl)
					}
					w.WriteHeader(http.StatusOK)
					_, _ = io.Copy(w, resp.Body)
					return
				}
			}
		}
		if allowedHLS == "" {
			http.Error(w, "MP4 動画の取得に失敗しました", http.StatusBadGateway)
			return
		}
	}

	// HLS path: lossless remux to temp MP4 via ffmpeg, then stream back.
	tmpFile, err := os.CreateTemp("", "ssc_trailer_*.mp4")
	if err != nil {
		http.Error(w, "一時ファイルの作成に失敗しました: "+err.Error(), http.StatusInternalServerError)
		return
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmpPath)

	if _, err := DownloadTrailer(r.Context(), MovieItem{HLSURL: allowedHLS}, tmpPath); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	f, err := os.Open(tmpPath)
	if err != nil {
		http.Error(w, "生成した動画を開けませんでした: "+err.Error(), http.StatusInternalServerError)
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "video/mp4")
	w.Header().Set("Content-Disposition", disposition)
	if st, err := f.Stat(); err == nil {
		w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func (s *LocalTrailerServer) handlePlayer(w http.ResponseWriter, r *http.Request) {
	hlsRaw := r.URL.Query().Get("hls")
	mp4Raw := r.URL.Query().Get("mp4")
	title := r.URL.Query().Get("title")
	storeURL := r.URL.Query().Get("store")
	if title == "" {
		title = "Steam Trailer"
	}

	hlsProxied := ""
	if hlsRaw != "" {
		if _, ok := isAllowedSteamMediaURL(hlsRaw); ok {
			hlsProxied = "/hls?url=" + url.QueryEscape(hlsRaw)
		}
	}
	mp4Proxied := ""
	if mp4Raw != "" {
		if _, ok := isAllowedSteamMediaURL(mp4Raw); ok {
			mp4Proxied = "/hls?url=" + url.QueryEscape(mp4Raw)
		}
	}

	dlURL := ""
	dlFileName := SanitizeTrailerFilename(title, "")
	if hlsProxied != "" || mp4Proxied != "" {
		dq := url.Values{}
		if hlsRaw != "" {
			dq.Set("hls", hlsRaw)
		}
		if mp4Raw != "" {
			dq.Set("mp4", mp4Raw)
		}
		dq.Set("name", title)
		dlURL = "/download?" + dq.Encode()
	}

	actionsHTML := ""
	if dlURL != "" {
		actionsHTML += `<button type="button" class="btn btn-save" id="dlBtn">⬇ 動画を保存 (.mp4)</button>`
	}
	if storeURL != "" {
		actionsHTML += fmt.Sprintf(`<a class="btn" href="%s" target="_blank" rel="noopener">Steamストアを開く</a>`, html.EscapeString(storeURL))
	}

	targetW, targetH := TrailerWindowSize()

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="ja">
<head>
<meta charset="utf-8">
<title>%s</title>
<style>
  * { box-sizing: border-box; }
  html, body { margin: 0; padding: 0; height: 100%%; overflow: hidden; background: #10161e; color: #e6edf5; font-family: "Yu Gothic UI", "BIZ UDPGothic", sans-serif; }
  .shell { display: flex; flex-direction: column; height: 100vh; padding: 10px 14px 12px; gap: 8px; }
  .hdr { display: flex; align-items: center; justify-content: space-between; gap: 10px; flex-shrink: 0; }
  h1 { font-size: 15px; margin: 0; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .actions { display: flex; align-items: center; gap: 8px; flex-shrink: 0; }
  .btn { background: #1a9fff; color: #fff; text-decoration: none; padding: 5px 11px; border-radius: 4px; font-size: 12px; white-space: nowrap; border: none; cursor: pointer; font-family: inherit; }
  .btn-save { background: #2d7a46; }
  .btn-save:hover:not(:disabled) { background: #369354; }
  .btn:disabled { opacity: 0.55; cursor: default; }
  .stage { flex: 1; min-height: 0; display: flex; align-items: center; justify-content: center; background: #000; border-radius: 6px; overflow: hidden; }
  video { width: 100%%; height: 100%%; object-fit: contain; background: #000; }
  .foot { display: flex; justify-content: space-between; align-items: center; font-size: 12px; color: #8fa9bc; flex-shrink: 0; }
</style>
<script src="https://cdn.jsdelivr.net/npm/hls.js@1"></script>
</head>
<body>
<div class="shell">
  <div class="hdr">
    <h1>%s</h1>
    <div class="actions">%s</div>
  </div>
  <div class="stage"><video id="v" controls autoplay playsinline></video></div>
  <div class="foot"><span id="msg">読み込み中...</span><span>Esc キーで閉じる</span></div>
</div>
<script>
const video = document.getElementById('v');
const msg = document.getElementById('msg');
const dlBtn = document.getElementById('dlBtn');
const hlsSrc = %q;
const mp4Src = %q;
const dlURL = %q;
const dlFileName = %q;
const targetW = %d;
const targetH = %d;

if (dlBtn && dlURL) {
  dlBtn.addEventListener('click', async () => {
    dlBtn.disabled = true;
    const origText = dlBtn.textContent;
    dlBtn.textContent = '保存準備中...';
    msg.textContent = 'MP4 動画を準備・ダウンロード中...';
    try {
      const resp = await fetch(dlURL);
      if (!resp.ok) {
        const errText = (await resp.text()).trim() || ('HTTP ' + resp.status);
        msg.textContent = '保存失敗: ' + errText;
        return;
      }
      const blob = await resp.blob();
      const objURL = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = objURL;
      a.download = dlFileName;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(objURL), 10000);
      msg.textContent = '動画の保存を開始しました (' + dlFileName + ')';
    } catch (e) {
      msg.textContent = '保存エラー: ' + (e && e.message ? e.message : e);
    } finally {
      dlBtn.disabled = false;
      dlBtn.textContent = origText;
    }
  });
}

// Apply remembered size even when the browser reuses an existing process.
try {
  if (Math.abs(window.outerWidth - targetW) > 8 || Math.abs(window.outerHeight - targetH) > 8) {
    window.resizeTo(targetW, targetH);
  }
} catch (e) {}

let sizeSaveTimer = null;
let readyToTrackSize = false;
setTimeout(() => { readyToTrackSize = true; }, 500);

function reportWindowSize() {
  const w = Math.round(window.outerWidth || window.innerWidth || 0);
  const h = Math.round(window.outerHeight || window.innerHeight || 0);
  if (w < 420 || h < 280) return;
  const endpoint = '/window-size?w=' + w + '&h=' + h;
  if (navigator.sendBeacon) {
    navigator.sendBeacon(endpoint);
  } else {
    fetch(endpoint, { method: 'POST', keepalive: true }).catch(() => {});
  }
}

window.addEventListener('resize', () => {
  if (!readyToTrackSize) return;
  clearTimeout(sizeSaveTimer);
  sizeSaveTimer = setTimeout(reportWindowSize, 250);
});
window.addEventListener('beforeunload', reportWindowSize);
window.addEventListener('pagehide', reportWindowSize);

window.addEventListener('keydown', (e) => {
  if (e.key === 'Escape') {
    reportWindowSize();
    window.close();
  }
});

function play() {
  if (hlsSrc && window.Hls && Hls.isSupported()) {
    const hls = new Hls();
    hls.loadSource(hlsSrc);
    hls.attachMedia(video);
    hls.on(Hls.Events.MANIFEST_PARSED, () => {
      msg.textContent = '再生中 (HLS)';
      video.play().catch(() => { msg.textContent = '自動再生がブロックされました。再生ボタンを押してください。'; });
    });
    hls.on(Hls.Events.ERROR, (ev, data) => {
      if (data.fatal && mp4Src) {
        video.src = mp4Src;
        video.play().catch(() => {});
      } else if (data.fatal) {
        msg.textContent = '動画の読み込みに失敗しました。右上の「Steamストアを開く」からお試しください。';
      }
    });
  } else if (hlsSrc && video.canPlayType('application/vnd.apple.mpegurl')) {
    video.src = hlsSrc;
    video.play().catch(() => {});
    msg.textContent = '再生中 (Native HLS)';
  } else if (mp4Src) {
    video.src = mp4Src;
    video.play().catch(() => {});
    msg.textContent = '再生中 (MP4)';
  } else {
    msg.textContent = '再生可能な動画ソースが見つかりませんでした。';
  }
}
play();
</script>
</body>
</html>`, html.EscapeString(title), html.EscapeString(title), actionsHTML, hlsProxied, mp4Proxied, dlURL, dlFileName, targetW, targetH)
}
