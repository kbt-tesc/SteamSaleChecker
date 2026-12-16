package steam

import (
	"net/url"
	"strings"
	"testing"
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
