package ui

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"steam-sale-checker/internal/config"
	"steam-sale-checker/internal/jpdev"
	"steam-sale-checker/internal/steam"
)

func TestNewAppUIInitializesAndRendersOwnedWishlistFeatures(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	dataDir := t.TempDir()
	appUI := NewAppUI(a, dataDir)
	if appUI.Window() == nil {
		t.Fatal("expected non-nil window")
	}

	appUI.ownedSet = map[int]bool{100: true}
	appUI.wishlistSet = map[int]bool{200: true, 300: true}
	appUI.tagNameByID = map[int]string{
		122:   "RPG",
		4434:  "JRPG",
		1716:  "ローグライク",
		3964:  "ドット絵",
		1628:  "メトロイドヴァニア",
	}
	appUI.tagIDByName = map[string]int{
		"rpg":       122,
		"jrpg":      4434,
		"ローグライク":    1716,
		"ドット絵":      3964,
		"メトロイドヴァニア": 1628,
	}

	appUI.allGames = []classifiedGame{
		{
			Game: steam.GameItem{
				AppID:              100,
				Name:               "所持済みテストゲーム",
				Developers:         []string{"CAPCOM Co., Ltd."},
				Publishers:         []string{"CAPCOM Co., Ltd."},
				FormattedOriginal:  "¥7,899",
				FormattedFinal:     "¥3,510",
				OriginalPriceCents: 789900,
				FinalPriceCents:    351000,
				DiscountPercent:    56,
			},
			Origin: jpdev.Result{Origin: jpdev.OriginJP, Reason: "内蔵辞書"},
		},
		{
			Game: steam.GameItem{
				AppID:              200,
				Name:               "ウィッシュリスト割引中ゲーム",
				Developers:         []string{"FromSoftware, Inc."},
				Publishers:         []string{"FromSoftware, Inc."},
				TagIDs:             []int{4434, 1716, 3964},
				FormattedOriginal:  "¥8,690",
				FormattedFinal:     "¥4,345",
				OriginalPriceCents: 869000,
				FinalPriceCents:    434500,
				DiscountPercent:    50,
				WinSupport:         true,
				SteamDeckCompat:    3,
				ReviewCount:        50000,
				ReviewPercent:      93,
				ReviewScoreLabel:   "非常に好評",
				ReleaseDateUnix:    1645744080,
				HeaderURL:          "https://example.invalid/header.jpg",
				Screenshots:        []string{"https://example.invalid/ss1.jpg", "https://example.invalid/ss2.jpg"},
			},
			Origin: jpdev.Result{Origin: jpdev.OriginJP, Reason: "内蔵辞書"},
		},
		{
			Game: steam.GameItem{
				AppID:           300,
				Name:            "ウィッシュリスト定価ゲーム",
				Developers:      []string{"Pocketpair"},
				Publishers:      []string{"Pocketpair"},
				FormattedFinal:  "¥3,400",
				FinalPriceCents: 340000,
				DiscountPercent: 0,
			},
			Origin: jpdev.Result{Origin: jpdev.OriginJP, Reason: "内蔵辞書"},
		},
	}

	appUI.applyFiltersAndSort()
	if len(appUI.filteredGames) != 3 {
		t.Fatalf("expected 3 items, got %d", len(appUI.filteredGames))
	}

	// Render both discounted + non-discounted rows and detail panel
	rowObj := appUI.gameList.CreateItem()
	appUI.gameList.UpdateItem(0, rowObj)
	appUI.gameList.UpdateItem(1, rowObj)
	appUI.gameList.UpdateItem(2, rowObj)

	appUI.selectedIdx = 1
	appUI.updateDetailPanel()
	if len(appUI.detailThumbs) != 3 {
		t.Fatalf("expected 3 media thumbnails (header + 2 screenshots), got %d", len(appUI.detailThumbs))
	}
	appUI.selectDetailMedia(1)
	if len(appUI.detailTagChips.Objects) != 3 {
		t.Fatalf("expected 3 clickable tag chips, got %d", len(appUI.detailTagChips.Objects))
	}
	appUI.selectedIdx = 2
	appUI.updateDetailPanel()

	// Test max price & min review filters
	appUI.maxPriceSelect.SetSelected("¥4,000以下") // unknown option falls back to 0
	appUI.maxPriceSelect.SetSelected("¥5,000以下")
	if len(appUI.filteredGames) != 3 {
		t.Fatalf("expected 3 items under ¥5,000, got %d", len(appUI.filteredGames))
	}
	appUI.maxPriceSelect.SetSelected("¥3,000以下")
	if len(appUI.filteredGames) != 0 {
		t.Fatalf("expected 0 items under ¥3,000, got %d", len(appUI.filteredGames))
	}
	appUI.maxPriceSelect.SetSelected("価格すべて")

	appUI.minReviewSelect.SetSelected("非常に好評(80%+)")
	if len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 200 {
		t.Fatalf("expected 1 game with >=80%% review, got %d", len(appUI.filteredGames))
	}
	appUI.minReviewSelect.SetSelected("評価すべて")

	// Test dark/light theme toggle & persistence
	if !appUI.isDark() {
		t.Fatalf("expected dark theme by default")
	}
	appUI.toggleTheme()
	if appUI.isDark() {
		t.Fatalf("expected light theme after toggle")
	}
	appUI.toggleTheme()

	// Test "所持済みを隠す" filter and persistence
	appUI.hideOwnedCheck.SetChecked(true)
	if len(appUI.filteredGames) != 2 {
		t.Fatalf("expected 2 items after hiding owned, got %d", len(appUI.filteredGames))
	}
	reloadedCfg, err := config.Load(filepath.Join(dataDir, "config.json"))
	if err != nil || !reloadedCfg.HideOwned {
		t.Fatalf("expected HideOwned=true persisted in config.json, got %+v err=%v", reloadedCfg, err)
	}

	// Test "★WLのみ" filter
	appUI.hideOwnedCheck.SetChecked(false)
	appUI.wishlistOnlyCheck.SetChecked(true)
	if len(appUI.filteredGames) != 2 {
		t.Fatalf("expected 2 wishlisted items, got %d", len(appUI.filteredGames))
	}

	// Test "ウィッシュリスト優先" sort
	appUI.wishlistOnlyCheck.SetChecked(false)
	appUI.sortSelect.SetSelected("ウィッシュリスト優先")
	if !appUI.isWishlisted(appUI.filteredGames[0].Game.AppID) {
		t.Fatalf("expected wishlisted game first under ウィッシュリスト優先 sort")
	}

	// Test tag resolution for server-side tag search (case-insensitive & multi-tag with full-width space).
	if ids, names, ok := appUI.resolveSearchTags("jrpg"); !ok || len(ids) != 1 || ids[0] != 4434 || names[0] != "JRPG" {
		t.Fatalf("expected JRPG tag match, got ids=%v names=%v ok=%v", ids, names, ok)
	}
	if ids, _, ok := appUI.resolveSearchTags("ドット絵　ローグライク"); !ok || len(ids) != 2 {
		t.Fatalf("expected 2 multi-tag matches, got ids=%v ok=%v", ids, ok)
	}
	if _, _, ok := appUI.resolveSearchTags("モンスターハンター"); ok {
		t.Fatalf("expected non-tag title query to fall back to keyword search")
	}

	// Exercise imeEntry focus & typing hooks to verify zero panic.
	appUI.searchEntry.FocusGained()
	appUI.searchEntry.TypedRune('あ')
	appUI.searchEntry.SetText("")

	// Typing in searchEntry must NOT filter until triggerSearch() is called (wishlist mode test, including tag search!).
	appUI.viewModeSelect.Selected = viewModeWishlistAll
	appUI.searchEntry.SetText("ドット絵 ローグライク")
	if len(appUI.filteredGames) != 3 {
		t.Fatalf("typing alone should not filter before clicking Search, got %d items", len(appUI.filteredGames))
	}
	appUI.triggerSearch()
	if len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 200 {
		t.Fatalf("expected 1 tag-matching wishlist item after triggerSearch, got %d", len(appUI.filteredGames))
	}
	appUI.clearSearch()
	if len(appUI.filteredGames) != 3 {
		t.Fatalf("expected 3 items after clearSearch, got %d", len(appUI.filteredGames))
	}
	appUI.viewModeSelect.Selected = viewModeSales

	// Test pager state transitions
	appUI.totalMatching = 250
	appUI.currentOffset = 0
	appUI.nextFetchOffset = 100
	appUI.updatePagerControls(false)
	if !appUI.prevPageBtn.Disabled() || appUI.nextPageBtn.Disabled() || appUI.loadMoreBtn.Disabled() {
		t.Fatalf("unexpected pager button state on page 1")
	}

	appUI.currentOffset = 100
	appUI.nextFetchOffset = 200
	appUI.updatePagerControls(false)
	if appUI.prevPageBtn.Disabled() || appUI.firstPageBtn.Disabled() || appUI.nextPageBtn.Disabled() {
		t.Fatalf("unexpected pager button state on page 2")
	}

	appUI.currentOffset = 200
	appUI.nextFetchOffset = 250
	appUI.updatePagerControls(false)
	if !appUI.nextPageBtn.Disabled() || !appUI.loadMoreBtn.Disabled() {
		t.Fatalf("expected next/loadMore disabled on last page")
	}

	if img := appUI.Window().Canvas().Capture(); img == nil || img.Bounds().Empty() {
		t.Fatal("failed to capture updated UI canvas")
	}

	// Test 90%+ discount option and Controller / VR criteria mapping + wishlist filtering
	appUI.discountSelect.SetSelected("90%以上")
	if got := appUI.selectedMinDiscount(); got != 90 {
		t.Fatalf("expected 90%% min discount, got %d", got)
	}
	appUI.discountSelect.SetSelected("1%以上")

	appUI.allGames[0].Game.ControllerFull = true
	appUI.allGames[0].Game.ControllerSupported = true
	appUI.allGames[1].Game.ControllerSupported = true
	appUI.allGames[1].Game.VRSupported = true
	appUI.allGames[2].Game.VRSupported = true
	appUI.allGames[2].Game.VROnly = true

	appUI.viewModeSelect.Selected = viewModeWishlistAll
	appUI.controllerSelect.SetSelected("フルコントローラー")
	if appUI.selectedControllerFilter() != steam.ControllerFilterFull || len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 100 {
		t.Fatalf("expected 1 full-controller game, got %d", len(appUI.filteredGames))
	}
	appUI.controllerSelect.SetSelected("コントローラー対応")
	if appUI.selectedControllerFilter() != steam.ControllerFilterAny || len(appUI.filteredGames) != 2 {
		t.Fatalf("expected 2 controller-supported games, got %d", len(appUI.filteredGames))
	}
	appUI.controllerSelect.SetSelected("すべて")

	appUI.vrSelect.SetSelected("VR対応")
	if appUI.selectedVRFilter() != steam.VRFilterSupported || len(appUI.filteredGames) != 2 {
		t.Fatalf("expected 2 VR-supported games, got %d", len(appUI.filteredGames))
	}
	appUI.vrSelect.SetSelected("VR専用")
	if appUI.selectedVRFilter() != steam.VRFilterOnly || len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 300 {
		t.Fatalf("expected 1 VR-only game, got %d", len(appUI.filteredGames))
	}
	appUI.vrSelect.SetSelected("すべて")
}

func TestFastScrollMultiplier(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()

	// Compare standard VScroll vs fastVScroll (3x)
	tall1 := canvas.NewRectangle(nil)
	tall1.SetMinSize(fyne.NewSize(200, 1200))
	std := container.NewVScroll(tall1)
	std.Resize(fyne.NewSize(200, 300))

	tall2 := canvas.NewRectangle(nil)
	tall2.SetMinSize(fyne.NewSize(200, 1200))
	fast := newFastVScroll(tall2, 3.0)
	fast.Resize(fyne.NewSize(200, 300))

	ev := &fyne.ScrollEvent{Scrolled: fyne.Delta{DY: -20}}
	std.Scrolled(ev)
	fast.Scrolled(ev)

	if std.Offset.Y <= 0 {
		t.Fatalf("expected standard scroll to move, got %v", std.Offset.Y)
	}
	if fast.Offset.Y != std.Offset.Y*3 {
		t.Fatalf("expected fastVScroll offset %.1f to be 3x standard %.1f", fast.Offset.Y, std.Offset.Y)
	}

	// Verify listScrollWrapper multiplies vertical wheel scroll by 3x on widget.List
	var lst *widget.List
	lst = widget.NewList(
		func() int { return 40 },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("item")
			return newListScrollWrapper(lbl, func() *widget.List { return lst }, 3.0)
		},
		func(_ widget.ListItemID, _ fyne.CanvasObject) {},
	)
	w := a.NewWindow("scroll-test")
	w.SetContent(lst)
	w.Resize(fyne.NewSize(300, 200))
	lst.Resize(fyne.NewSize(300, 200))

	rowObj := lst.CreateItem().(*listScrollWrapper)
	rowObj.Scrolled(&fyne.ScrollEvent{Scrolled: fyne.Delta{DY: -25}})
	if got := lst.GetScrollOffset(); got < 70 || got > 80 {
		t.Fatalf("expected listScrollWrapper to scroll ~75px (3x25), got %.1f", got)
	}
}
