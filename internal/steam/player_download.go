package steam

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// ErrFFmpegRequired is returned when an HLS stream cannot be remuxed by the built-in
// pure-Go fMP4 remuxer (e.g. legacy MPEG-TS) and ffmpeg is not installed.
var ErrFFmpegRequired = errors.New("この動画形式の保存には ffmpeg が必要です")

// SanitizeTrailerFilename builds a safe Windows/POSIX .mp4 filename from game and movie names.
func SanitizeTrailerFilename(gameTitle, movieName string) string {
	base := strings.TrimSpace(gameTitle)
	mv := strings.TrimSpace(movieName)
	mv = strings.TrimPrefix(mv, "▶")
	mv = strings.TrimSpace(mv)
	if mv != "" && !strings.EqualFold(mv, base) {
		if base == "" {
			base = mv
		} else {
			base = base + "_" + mv
		}
	}
	if base == "" {
		base = "steam_trailer"
	}

	var b strings.Builder
	b.Grow(len(base))
	lastUnderscore := false
	for _, r := range base {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"/\|?*`, r) {
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
			continue
		}
		if unicode.IsSpace(r) {
			if !lastUnderscore {
				b.WriteByte('_')
				lastUnderscore = true
			}
			continue
		}
		b.WriteRune(r)
		lastUnderscore = false
	}

	cleaned := strings.Trim(b.String(), " ._")
	if cleaned == "" {
		cleaned = "steam_trailer"
	}

	// Keep filename comfortably short for Windows MAX_PATH.
	runes := []rune(cleaned)
	if len(runes) > 84 {
		cleaned = strings.TrimRight(string(runes[:84]), " ._")
	}
	if cleaned == "" {
		cleaned = "steam_trailer"
	}
	if !strings.HasSuffix(strings.ToLower(cleaned), ".mp4") {
		cleaned += ".mp4"
	}
	return cleaned
}

// HasFFmpeg reports whether an ffmpeg executable is available for HLS-to-MP4 saving.
func HasFFmpeg() bool {
	return findFFmpeg() != ""
}

// DownloadTrailer saves a Steam trailer movie as an .mp4 file at destPath.
// It prefers direct MP4 download when available and falls back to lossless HLS remuxing via ffmpeg.
func DownloadTrailer(ctx context.Context, m MovieItem, destPath string) (method string, err error) {
	if strings.TrimSpace(destPath) == "" {
		return "", fmt.Errorf("保存先パスが空です")
	}
	if dir := filepath.Dir(destPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", fmt.Errorf("保存先フォルダ作成失敗: %w", err)
		}
	}

	partPath := destPath + ".part"
	_ = os.Remove(partPath)
	defer func() {
		if err != nil {
			_ = os.Remove(partPath)
		}
	}()

	var mp4Err error
	if m.MP4URL != "" {
		if u, ok := isAllowedSteamMediaURL(m.MP4URL); ok {
			mp4Err = downloadDirectMP4(ctx, u.String(), partPath)
			if mp4Err == nil {
				if err := replaceFile(partPath, destPath); err != nil {
					return "", err
				}
				return "MP4直接保存", nil
			}
			_ = os.Remove(partPath)
		}
	}

	if m.HLSURL != "" {
		if u, ok := isAllowedSteamMediaURL(m.HLSURL); ok {
			// 1. Try built-in pure-Go lossless fMP4 HLS remuxer first (zero external dependencies).
			pureErr := downloadHLSViaPureGo(ctx, u.String(), partPath)
			if pureErr == nil {
				if err := replaceFile(partPath, destPath); err != nil {
					return "", err
				}
				return "HLS→MP4保存 (内蔵)", nil
			}
			_ = os.Remove(partPath)

			// 2. Fallback to ffmpeg for legacy MPEG-TS or unusual HLS streams.
			ffmpegPath := findFFmpeg()
			if ffmpegPath == "" {
				if mp4Err != nil {
					return "", fmt.Errorf("%w（MP4取得失敗: %v / 内蔵変換失敗: %v）", ErrFFmpegRequired, mp4Err, pureErr)
				}
				return "", fmt.Errorf("%w（内蔵変換非対応: %v）", ErrFFmpegRequired, pureErr)
			}
			if err := downloadHLSViaFFmpeg(ctx, ffmpegPath, u.String(), partPath); err != nil {
				return "", err
			}
			if err := replaceFile(partPath, destPath); err != nil {
				return "", err
			}
			return "HLS→MP4保存 (ffmpeg)", nil
		}
	}

	if mp4Err != nil {
		return "", mp4Err
	}
	return "", fmt.Errorf("保存可能な動画URLが見つかりませんでした")
}

func downloadDirectMP4(ctx context.Context, rawURL, outPath string) error {
	cli := &http.Client{Timeout: 5 * time.Minute}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "SteamSaleChecker/0.1")

	resp, err := cli.Do(req)
	if err != nil {
		return fmt.Errorf("MP4 ダウンロード失敗: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("MP4 取得エラー: HTTP %d", resp.StatusCode)
	}

	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("ファイル作成失敗: %w", err)
	}
	n, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("書き込み失敗: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("ファイルクローズ失敗: %w", closeErr)
	}
	if n == 0 {
		return fmt.Errorf("ダウンロードされた動画が空でした")
	}
	return nil
}

func downloadHLSViaFFmpeg(ctx context.Context, ffmpegPath, hlsURL, outPath string) error {
	cmd := exec.CommandContext(ctx, ffmpegPath,
		"-y",
		"-loglevel", "error",
		"-user_agent", "SteamSaleChecker/0.1",
		"-i", hlsURL,
		"-c", "copy",
		"-movflags", "+faststart",
		"-f", "mp4",
		outPath,
	)
	hideCmdWindow(cmd)

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			if len(detail) > 220 {
				detail = detail[:220] + "..."
			}
			return fmt.Errorf("ffmpeg 変換失敗: %s", detail)
		}
		return fmt.Errorf("ffmpeg 変換失敗: %w", err)
	}

	st, err := os.Stat(outPath)
	if err != nil || st.Size() == 0 {
		return fmt.Errorf("ffmpeg の出力ファイルが空でした")
	}
	return nil
}

func replaceFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	// On Windows os.Rename fails if dst already exists.
	_ = os.Remove(dst)
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("ファイル保存失敗: %w", err)
	}
	return nil
}
