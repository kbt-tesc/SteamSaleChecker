package showcase

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lists.json")
	nl := NewNamedList("2026・Steamオータムセール")
	nl.Items = SampleItems()[:2]
	nl.Style.Columns = 2
	nl.Style.CornerOverflow = OverflowInset
	nl.Style.BadgeStyle.PosV = BadgePosBottom
	nl.Style.BadgeStyle.PosH = BadgePosLeft

	if err := SaveStore(path, &Store{Lists: []*NamedList{nl}}); err != nil {
		t.Fatalf("SaveStore failed: %v", err)
	}

	loaded, err := LoadStore(path)
	if err != nil {
		t.Fatalf("LoadStore failed: %v", err)
	}
	if len(loaded.Lists) != 1 {
		t.Fatalf("expected 1 list, got %d", len(loaded.Lists))
	}
	got := loaded.Lists[0]
	if got.Name != nl.Name || len(got.Items) != 2 {
		t.Fatalf("unexpected loaded list: %+v", got)
	}
	if got.Style.Columns != 2 || got.Style.CornerOverflow != OverflowInset || got.Style.BadgeStyle.PosV != BadgePosBottom {
		t.Fatalf("style fields did not round-trip: %+v", got.Style)
	}

	// Verify AllowDuplicates defaults to false (replaces existing AppID) and when true appends independent entries
	dupList := NewNamedList("重複テスト")
	if dupList.AllowDuplicates {
		t.Fatalf("expected AllowDuplicates default false")
	}
	item1 := ListItem{AppID: 1245620, Title: "ELDEN RING", Headline: "見出しA", Body: "本文A"}
	item2 := ListItem{AppID: 1245620, Title: "ELDEN RING", Headline: "見出しB", Body: "本文B"}
	if idx, replaced := dupList.AddItem(item1); idx != 0 || replaced {
		t.Fatalf("first add unexpected: idx=%d replaced=%v", idx, replaced)
	}
	if idx, replaced := dupList.AddItem(item2); idx != 0 || !replaced || len(dupList.Items) != 1 || dupList.Items[0].Headline != "見出しB" {
		t.Fatalf("duplicate with AllowDuplicates=false should replace in place, got len=%d items=%+v", len(dupList.Items), dupList.Items)
	}

	dupList.AllowDuplicates = true
	item3 := ListItem{AppID: 1245620, Title: "ELDEN RING", Headline: "見出しC", Body: "本文C"}
	if idx, replaced := dupList.AddItem(item3); idx != 1 || replaced || len(dupList.Items) != 2 {
		t.Fatalf("duplicate with AllowDuplicates=true should append, got idx=%d replaced=%v len=%d", idx, replaced, len(dupList.Items))
	}
	if dupList.Items[0].Headline != "見出しB" || dupList.Items[1].Headline != "見出しC" || dupList.Items[0].Body == dupList.Items[1].Body {
		t.Fatalf("expected independent headlines and bodies on duplicate entries: %+v", dupList.Items)
	}

	// Verify persisted HTML entities in existing lists.json are decoded on LoadStore
	rawPath := filepath.Join(t.TempDir(), "entities.json")
	rawJSON := `{"lists":[{"id":"l1","name":"Test","items":[{"app_id":1,"title":"A &amp; B&#39;s Quest","primary_tags":["Action &amp; RPG","Co-op"],"headline":"Best &amp;amp; Fun","body":"Buy &quot;Now&quot;","badges":["A &amp; B"]}]}]}`
	if err := os.WriteFile(rawPath, []byte(rawJSON), 0o644); err != nil {
		t.Fatalf("write entities.json: %v", err)
	}
	entStore, err := LoadStore(rawPath)
	if err != nil {
		t.Fatalf("LoadStore entities.json: %v", err)
	}
	gotIt := entStore.Lists[0].Items[0]
	if gotIt.Title != "A & B's Quest" || gotIt.PrimaryTags[0] != "Action & RPG" || gotIt.Headline != "Best & Fun" || gotIt.Body != `Buy "Now"` || gotIt.Badges[0] != "A & B" {
		t.Fatalf("expected HTML entities decoded on LoadStore, got %+v", gotIt)
	}
}

func TestRenderSheetDimensionsClipInsetAndPNGExport(t *testing.T) {
	items := SampleItems() // 6 items
	st := DefaultSheetStyle()
	st.Columns = 3
	st.CardWidth = 560
	st.CardHeight = 148
	st.OuterPadding = 24
	st.GridGapX = 14
	st.GridGapY = 12

	img := RenderSheet("2026・Steamオータムセール", items, st, nil)
	if img == nil {
		t.Fatal("expected non-nil rendered image")
	}
	wantW := 24*2 + 3*560 + 2*14
	if img.Bounds().Dx() != wantW {
		t.Fatalf("expected width %d, got %d", wantW, img.Bounds().Dx())
	}
	if img.Bounds().Dy() < 350 {
		t.Fatalf("expected height >= 350 for 2 rows + header, got %d", img.Bounds().Dy())
	}

	// Verify PNG encoding and decoding
	outPath := filepath.Join(t.TempDir(), "showcase.png")
	if customOut := os.Getenv("SHOWCASE_SAMPLE_OUT"); customOut != "" {
		outPath = customOut
	}
	if err := SavePNG(outPath, img); err != nil {
		t.Fatalf("SavePNG failed: %v", err)
	}
	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open saved PNG: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode saved PNG: %v", err)
	}
	if decoded.Bounds() != img.Bounds() {
		t.Fatalf("decoded bounds %v != rendered bounds %v", decoded.Bounds(), img.Bounds())
	}

	// Exercise inset overflow, fit_width thumbnail, bottom-left badges, strike price, transparent original bg, 2 columns
	st2 := DefaultSheetStyle()
	st2.Columns = 2
	st2.CornerOverflow = OverflowInset
	st2.ThumbFit = ThumbFitWidth
	st2.CardShadow = false
	st2.OrigPriceStyle.DisplayMode = PriceModeStrike
	st2.OrigPriceStyle.BgColor = "transparent"
	st2.BadgeStyle.PosV = BadgePosBottom
	st2.BadgeStyle.PosH = BadgePosLeft
	st2.BadgeStyle.Labels.Lowest = "最安"
	st2.BadgeStyle.Labels.Controller = "PAD"
	st2.BadgeStyle.Colors.Lowest = "#FF00AA"
	if got := resolveBadgeDisplayText("最安値", st2.BadgeStyle.Labels); got != "最安" {
		t.Fatalf("expected custom lowest badge '最安', got %q", got)
	}
	if bg, _ := badgeColorsForLabel("最安値", st2.BadgeStyle.Colors); bg.R != 0xFF || bg.G != 0x00 || bg.B != 0xAA {
		t.Fatalf("expected custom lowest badge color #FF00AA, got %+v", bg)
	}
	if got := resolveBadgeDisplayText("コントローラー対応", st2.BadgeStyle.Labels); got != "PAD" {
		t.Fatalf("expected custom controller badge 'PAD', got %q", got)
	}
	if !isBadgeVisible("最安値", st2.BadgeStyle.Hidden) || !isBadgeVisible("日本語対応", st2.BadgeStyle.Hidden) {
		t.Fatalf("expected badges visible by default")
	}
	st2.BadgeStyle.Hidden.Lowest = true
	st2.BadgeStyle.Hidden.Custom = true
	if isBadgeVisible("最安値", st2.BadgeStyle.Hidden) || isBadgeVisible("カスタム", st2.BadgeStyle.Hidden) {
		t.Fatalf("expected hidden badges to return false")
	}
	if !isBadgeVisible("日本語対応", st2.BadgeStyle.Hidden) {
		t.Fatalf("expected non-hidden badge to stay visible")
	}
	mockHeader := image.NewRGBA(image.Rect(0, 0, 460, 215))
	for y := 0; y < 215; y++ {
		for x := 0; x < 460; x++ {
			mockHeader.SetRGBA(x, y, color.RGBA{R: 40, G: 120, B: 200, A: 255})
		}
	}
	img2 := RenderSheet("", items[:3], st2, func(_ ListItem) image.Image { return mockHeader })
	if img2.Bounds().Dx() != 24*2+2*560+14 {
		t.Fatalf("unexpected 2-column width: %d", img2.Bounds().Dx())
	}
}
