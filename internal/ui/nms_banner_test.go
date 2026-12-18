package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestNMSFooterBannerEmbeddedDataAndLayout(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	img := loadEmbeddedNMSHeader()
	if img == nil {
		t.Fatal("expected embedded NMS header image to decode")
	}
	bounds := img.Bounds()
	if bounds.Dx() != 460 || bounds.Dy() != 215 {
		t.Fatalf("expected 460x215 embedded header image, got %dx%d", bounds.Dx(), bounds.Dy())
	}

	var openedURLs []string
	dark := true
	banner := newNMSFooterBanner(func() bool { return dark }, func(u string) {
		openedURLs = append(openedURLs, u)
	})

	if banner.Root() == nil {
		t.Fatal("expected non-nil banner root")
	}
	if banner.titleTxt.Text != "No Man's Sky" {
		t.Fatalf("unexpected title: %q", banner.titleTxt.Text)
	}
	if !strings.Contains(banner.devTxt.Text, "Hello Games") {
		t.Fatalf("expected developer Hello Games in %q", banner.devTxt.Text)
	}
	if banner.origPrice.text.Text != "¥ 6,500" || banner.finalPrice.Text != "¥ 2,600" || banner.discountBx.text.Text != "-60%" {
		t.Fatalf("unexpected price fields: %q -> %q (%q)", banner.origPrice.text.Text, banner.finalPrice.Text, banner.discountBx.text.Text)
	}
	if len(nmsAboutBlocks) < 5 {
		t.Fatalf("expected full game description blocks, got %d", len(nmsAboutBlocks))
	}

	// Render in a headless window and check reasonable footer height.
	w := a.NewWindow("nms-banner-test")
	w.SetContent(banner.Root())
	w.Resize(fyne.NewSize(1280, 160))

	minSz := banner.Root().MinSize()
	if minSz.Height < 100 || minSz.Height > 220 {
		t.Fatalf("expected compact permanent footer height between 100 and 220, got %.1f", minSz.Height)
	}

	// Tapping thumbnail and store button opens the Japanese Steam store URL.
	test.Tap(banner.thumb)
	test.Tap(banner.storeBtn)
	if len(openedURLs) != 2 {
		t.Fatalf("expected 2 store opens, got %d", len(openedURLs))
	}
	for i, got := range openedURLs {
		if got != nmsStoreURL {
			t.Fatalf("open[%d] = %q, want %q", i, got, nmsStoreURL)
		}
	}

	// Dark -> Light theme refresh updates background color.
	darkBg := banner.bg.FillColor
	dark = false
	banner.RefreshTheme()
	if banner.bg.FillColor == darkBg {
		t.Fatal("expected banner background color to change between dark and light mode")
	}
}

func TestAppUIAndShowcaseWindowAttachNMSFooter(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	appUI := NewAppUI(a, t.TempDir())
	if appUI.nmsBanner == nil || appUI.nmsBanner.Root() == nil {
		t.Fatal("expected AppUI to construct permanent NMS footer banner")
	}

	rootCont, ok := appUI.Window().Content().(*fyne.Container)
	if !ok {
		t.Fatalf("expected main window root to be *fyne.Container, got %T", appUI.Window().Content())
	}
	foundMain := false
	for _, obj := range rootCont.Objects {
		if obj == appUI.nmsBanner.Root() {
			foundMain = true
			break
		}
	}
	if !foundMain {
		t.Fatal("expected NMS footer banner to be attached to main window root container")
	}

	// Verify showcase window also attaches the permanent NMS footer banner.
	sw := newShowcaseWindow(appUI)
	if sw.nmsBanner == nil || sw.nmsBanner.Root() == nil {
		t.Fatal("expected showcaseWindow to construct permanent NMS footer banner")
	}
	swRoot, ok := sw.win.Content().(*fyne.Container)
	if !ok {
		t.Fatalf("expected showcase window root to be *fyne.Container, got %T", sw.win.Content())
	}
	foundShowcase := false
	for _, obj := range swRoot.Objects {
		if obj == sw.nmsBanner.Root() {
			foundShowcase = true
			break
		}
	}
	if !foundShowcase {
		t.Fatal("expected NMS footer banner to be attached to showcase window root container")
	}

	// Toggle theme should safely update both banners.
	appUI.showcaseWin = sw
	appUI.toggleTheme()
}
