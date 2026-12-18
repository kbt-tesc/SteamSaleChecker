package steam

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestParseSteamHTMLBlocks(t *testing.T) {
	raw := `
<h2>このゲームについて</h2>
<span class="bb_img_ctn"><video autoplay><source src="https://example.com/a.mp4"></video></span>
<p>「How to Fish」は最大4人まで遊べる、物理演算ベースの釣りシミュレーター！<br />
家へ帰る方法はただひとつ&hellip;釣りをマスターすることだった。</p>
<ul class="bb_ul">
  <li><strong>最大4人協力プレイ</strong>に対応</li>
  <li>100種類以上の魚 &amp; ギア</li>
</ul>
`
	blocks := ParseSteamHTMLBlocks(raw)
	if len(blocks) != 5 {
		t.Fatalf("expected 5 blocks (heading + 2 paragraphs + 2 bullets), got %d: %+v", len(blocks), blocks)
	}
	if blocks[0].Kind != DescBlockHeading || blocks[0].Text != "このゲームについて" {
		t.Fatalf("unexpected heading block: %+v", blocks[0])
	}
	if blocks[1].Kind != DescBlockText || !strings.Contains(blocks[1].Text, "「How to Fish」") || strings.Contains(blocks[1].Text, "<video") {
		t.Fatalf("unexpected text block[1]: %+v", blocks[1])
	}
	if blocks[2].Kind != DescBlockText || !strings.Contains(blocks[2].Text, "釣りをマスターすることだった。") {
		t.Fatalf("unexpected text block[2]: %+v", blocks[2])
	}
	if blocks[3].Kind != DescBlockBullet || blocks[3].Text != "最大4人協力プレイに対応" {
		t.Fatalf("unexpected bullet[0]: %+v", blocks[3])
	}
	if blocks[4].Kind != DescBlockBullet || blocks[4].Text != "100種類以上の魚 & ギア" {
		t.Fatalf("unexpected bullet[1]: %+v", blocks[4])
	}
}

func TestUnescapeSteamTextAndStoreItemDecoding(t *testing.T) {
	if got := unescapeSteamText("Rabbit &amp;amp; Bear&#39;s &quot;Game&quot;&nbsp;DX"); got != `Rabbit & Bear's "Game" DX` {
		t.Fatalf("unexpected unescapeSteamText output: %q", got)
	}

	dto := storeItemDTO{
		AppID:   1658280,
		Name:    "Eiyuden &amp; Chronicle&#39;s Rising",
		Visible: true,
	}
	dto.BasicInfo.ShortDescription = "Action &amp;amp; RPG &quot;Demo&quot;"
	dto.BasicInfo.Developers = []struct {
		Name string `json:"name"`
	}{{Name: "Rabbit &amp; Bear Studios"}}
	dto.BasicInfo.Publishers = []struct {
		Name string `json:"name"`
	}{{Name: "505 &amp; Games"}}
	dto.Reviews.SummaryFiltered.ReviewScoreLabel = "Very &amp; Positive"
	dto.BestPurchaseOption.DiscountPct = 50
	dto.BestPurchaseOption.FinalPriceInCents = "100000"
	dto.BestPurchaseOption.OriginalPriceInCents = "200000"
	dto.BestPurchaseOption.FormattedFinalPrice = "¥1,000"
	dto.BestPurchaseOption.FormattedOriginalPrice = "¥2,000"

	g, ok := convertStoreItem(dto, false, false)
	if !ok {
		t.Fatal("expected store item to convert")
	}
	if g.Name != "Eiyuden & Chronicle's Rising" {
		t.Errorf("Name = %q", g.Name)
	}
	if g.ShortDescription != `Action & RPG "Demo"` {
		t.Errorf("ShortDescription = %q", g.ShortDescription)
	}
	if len(g.Developers) != 1 || g.Developers[0] != "Rabbit & Bear Studios" {
		t.Errorf("Developers = %v", g.Developers)
	}
	if len(g.Publishers) != 1 || g.Publishers[0] != "505 & Games" {
		t.Errorf("Publishers = %v", g.Publishers)
	}
	if g.ReviewScoreLabel != "Very & Positive" {
		t.Errorf("ReviewScoreLabel = %q", g.ReviewScoreLabel)
	}

	blocks := ParseSteamHTMLBlocks(`<p>Double &amp;amp; encoded &amp;#39;quote&amp;#39;</p>`)
	if len(blocks) != 1 || blocks[0].Text != "Double & encoded 'quote'" {
		t.Fatalf("unexpected double-encoded HTML block: %+v", blocks)
	}
}

func TestParseJapaneseSteamHeadingPatterns(t *testing.T) {
	raw := `【商品概要】<br>
<strong>未知の新物質と、その利権を巡る抗争</strong><br>
辺境の開発惑星で再び確認された未知の新物質。<br><br>
■個性を極めた18ファイター<br>
リュウ、春麗などが集結。<br><br>
STORY<br>
数年前、一人の少年が保護された。<br><br>
・刺激に満ちた広大な世界<br>
オープンなフィールドが広がる。<br>
<blockquote>名作の続編がついに登場</blockquote>`

	blocks := ParseSteamHTMLBlocks(raw)
	wantKinds := []struct {
		kind DescBlockKind
		sub  string
	}{
		{DescBlockHeading, "【商品概要】"},
		{DescBlockSubHeading, "未知の新物質と、その利権を巡る抗争"},
		{DescBlockText, "辺境の開発惑星"},
		{DescBlockHeading, "個性を極めた18ファイター"},
		{DescBlockText, "リュウ"},
		{DescBlockHeading, "STORY"},
		{DescBlockText, "数年前"},
		{DescBlockSubHeading, "刺激に満ちた広大な世界"},
		{DescBlockText, "オープンなフィールド"},
		{DescBlockQuote, "名作の続編"},
	}
	if len(blocks) != len(wantKinds) {
		t.Fatalf("expected %d blocks, got %d: %+v", len(wantKinds), len(blocks), blocks)
	}
	for i, w := range wantKinds {
		if blocks[i].Kind != w.kind || !strings.Contains(blocks[i].Text, w.sub) {
			t.Errorf("block[%d] = (%v, %q), want (%v, containing %q)", i, blocks[i].Kind, blocks[i].Text, w.kind, w.sub)
		}
	}
}

func TestTrailerProxyHelpers(t *testing.T) {
	if _, ok := isAllowedSteamMediaURL("https://video.akamai.steamstatic.com/store_trailers/123/hls.m3u8"); !ok {
		t.Fatalf("expected steamstatic.com URL to be allowed")
	}
	if _, ok := isAllowedSteamMediaURL("https://evil.example.com/test.m3u8"); ok {
		t.Fatalf("expected non-steamstatic URL to be blocked")
	}

	base, _ := url.Parse("https://video.akamai.steamstatic.com/store_trailers/123/master.m3u8?t=1")
	line := `#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="audio",URI="audio_128.m3u8"`
	rewritten := rewriteM3U8TagURI(line, base)
	if !strings.Contains(rewritten, `URI="/hls?url=https%3A%2F%2Fvideo.akamai.steamstatic.com%2Fstore_trailers%2F123%2Faudio_128.m3u8"`) {
		t.Fatalf("unexpected rewritten m3u8 tag URI: %s", rewritten)
	}
}

func TestTrailerWindowSizePersistence(t *testing.T) {
	savedCh := make(chan [2]int, 1)
	ConfigureTrailerWindowSize(1200, 760, func(w, h int) {
		savedCh <- [2]int{w, h}
	})
	w, h := TrailerWindowSize()
	if w != 1200 || h != 760 {
		t.Fatalf("expected initial configured size 1200x760, got %dx%d", w, h)
	}

	req := httptest.NewRequest(http.MethodPost, "/window-size?w=1340&h=820", nil)
	rec := httptest.NewRecorder()
	defaultTrailerServer.handleWindowSize(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 No Content, got %d", rec.Code)
	}

	select {
	case got := <-savedCh:
		if got != [2]int{1340, 820} {
			t.Fatalf("expected callback with 1340x820, got %v", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for onSizeSaved callback")
	}

	w2, h2 := TrailerWindowSize()
	if w2 != 1340 || h2 != 820 {
		t.Fatalf("expected updated trailer size 1340x820, got %dx%d", w2, h2)
	}

	// Out-of-bounds sizes must be rejected cleanly
	badReq := httptest.NewRequest(http.MethodPost, "/window-size?w=50&h=50", nil)
	badRec := httptest.NewRecorder()
	defaultTrailerServer.handleWindowSize(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for tiny window size, got %d", badRec.Code)
	}
}

func TestSanitizeTrailerFilename(t *testing.T) {
	got := SanitizeTrailerFilename("ELDEN RING: Shadow/of*the?Erdtree", "▶ Official Trailer #1")
	if strings.ContainsAny(got, `<>:"/\|?*`) {
		t.Fatalf("filename still contains illegal chars: %q", got)
	}
	if !strings.HasSuffix(got, ".mp4") {
		t.Fatalf("expected .mp4 suffix, got %q", got)
	}
	if strings.Contains(got, "▶") {
		t.Fatalf("expected leading play icon stripped, got %q", got)
	}

	if empty := SanitizeTrailerFilename("...", ""); empty != "steam_trailer.mp4" {
		t.Fatalf("expected fallback steam_trailer.mp4, got %q", empty)
	}
}

func TestTrailerDownloadEndpointGuards(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/download?mp4=https://evil.example.com/a.mp4", nil)
	rec := httptest.NewRecorder()
	defaultTrailerServer.handleDownload(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-steamstatic URL, got %d", rec.Code)
	}

	pReq := httptest.NewRequest(http.MethodGet, "/player?hls=https://video.akamai.steamstatic.com/store_trailers/1/master.m3u8&title=TestGame", nil)
	pRec := httptest.NewRecorder()
	defaultTrailerServer.handlePlayer(pRec, pReq)
	if pRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for player page, got %d", pRec.Code)
	}
	if !strings.Contains(pRec.Body.String(), `id="dlBtn"`) {
		t.Fatalf("expected download button in trailer player HTML")
	}
}
