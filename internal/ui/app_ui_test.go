package ui

import (
	"image"
	"image/color"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"steam-sale-checker/internal/config"
	"steam-sale-checker/internal/jpdev"
	"steam-sale-checker/internal/showcase"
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

	// Exercise left-click selection AND right-click context menu on list row
	if wrap, ok := rowObj.(*listScrollWrapper); ok {
		wrap.Tapped(&fyne.PointEvent{})
		if appUI.selectedIdx != 2 {
			t.Fatalf("expected left-click on row to select index 2, got %d", appUI.selectedIdx)
		}
		wrap.TappedSecondary(&fyne.PointEvent{AbsolutePosition: fyne.NewPos(120, 140)})
		if len(appUI.Window().Canvas().Overlays().List()) == 0 {
			t.Fatalf("expected right-click context menu popup on game list row")
		}
		appUI.Window().Canvas().Overlays().Remove(appUI.Window().Canvas().Overlays().Top())
	}

	appUI.selectedIdx = 1
	appUI.updateDetailPanel()
	if appUI.copyTitleBtn.Disabled() || appUI.copyDevBtn.Disabled() || appUI.copyPubBtn.Disabled() {
		t.Fatalf("expected copyTitleBtn, copyDevBtn, and copyPubBtn enabled")
	}
	appUI.copyTitleBtn.OnTapped()
	if got := a.Clipboard().Content(); got != "ウィッシュリスト割引中ゲーム" {
		t.Fatalf("expected title copied to clipboard, got %q", got)
	}
	appUI.copyDevBtn.OnTapped()
	if got := a.Clipboard().Content(); got != "FromSoftware, Inc." {
		t.Fatalf("expected developer copied to clipboard, got %q", got)
	}
	appUI.copyPubBtn.OnTapped()
	if got := a.Clipboard().Content(); got != "FromSoftware, Inc." {
		t.Fatalf("expected publisher copied to clipboard, got %q", got)
	}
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

	// Row 1 search conditions must NOT immediately mutate filteredGames; they mark searchConditionsDirty until Search/Apply.
	appUI.viewModeSelect.Selected = viewModeWishlistAll
	appUI.clearSearchConditionsDirty()
	appUI.controllerSelect.SetSelected("フルコントローラー")
	if !appUI.searchConditionsDirty || appUI.searchBtn.Text != "検索 ●" {
		t.Fatalf("expected Row 1 controller change to mark searchConditionsDirty without immediate fetch")
	}
	if appUI.selectedControllerFilter() != steam.ControllerFilterFull {
		t.Fatalf("expected ControllerFilterFull, got %v", appUI.selectedControllerFilter())
	}
	appUI.applyFiltersAndSort()
	if len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 100 {
		t.Fatalf("expected 1 full-controller game after apply, got %d", len(appUI.filteredGames))
	}
	appUI.controllerSelect.SetSelected("コントローラー対応")
	appUI.applyFiltersAndSort()
	if appUI.selectedControllerFilter() != steam.ControllerFilterAny || len(appUI.filteredGames) != 2 {
		t.Fatalf("expected 2 controller-supported games, got %d", len(appUI.filteredGames))
	}
	appUI.controllerSelect.SetSelected("すべて")

	appUI.vrSelect.SetSelected("VR対応")
	appUI.applyFiltersAndSort()
	if appUI.selectedVRFilter() != steam.VRFilterSupported || len(appUI.filteredGames) != 2 {
		t.Fatalf("expected 2 VR-supported games, got %d", len(appUI.filteredGames))
	}
	appUI.vrSelect.SetSelected("VR専用")
	appUI.applyFiltersAndSort()
	if appUI.selectedVRFilter() != steam.VRFilterOnly || len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 300 {
		t.Fatalf("expected 1 VR-only game, got %d", len(appUI.filteredGames))
	}
	appUI.vrSelect.SetSelected("すべて")
	appUI.clearSearchConditionsDirty()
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

func TestShowcaseWindowAndItemExtraction(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	dataDir := t.TempDir()
	appUI := NewAppUI(a, dataDir)
	appUI.tagNameByID = map[int]string{
		4434: "JRPG",
		1716: "ローグライク",
		3964: "ドット絵",
		493:  "早期アクセス",
	}

	item := appUI.buildShowcaseItemFromGame(steam.GameItem{
		AppID:               555,
		Name:                "テストRPG",
		TagIDs:              []int{4434, 1716, 3964, 493},
		FormattedOriginal:   "¥4,000",
		FormattedFinal:      "¥2,000",
		DiscountPercent:     50,
		ShortDescription:    "テストの紹介文です。",
		ControllerSupported: true,
		VRSupported:         true,
	})
	if item.PrimaryTags[0] != "JRPG" || item.PrimaryTags[1] != "ローグライク" {
		t.Fatalf("expected top 2 tags [JRPG, ローグライク], got %+v", item.PrimaryTags)
	}
	if len(item.Badges) < 3 {
		t.Fatalf("expected auto badges for controller/VR/early-access, got %v", item.Badges)
	}

	sw := newShowcaseWindow(appUI)
	sw.activeList().Items = append(sw.activeList().Items, item)
	sw.loadActiveListToUI()
	sw.itemHeadEntry.SetText("注目の新作RPG！")
	sw.itemBodyEntry.FocusGained()
	sw.itemBodyEntry.SetText("1行目の紹介文です。\n2行目の紹介文です。")
	sw.itemBodyEntry.CursorRow = 1
	sw.itemBodyEntry.CursorColumn = 4
	sw.itemBodyEntry.TypedRune('あ')
	sw.itemBodyEntry.FocusLost()
	sw.applyItemEditsAndPreview()
	if sw.activeList().Items[0].Headline != "注目の新作RPG！" {
		t.Fatalf("expected edited headline saved on active list item")
	}
	sw.columnsSelect.SetSelected("2列")
	sw.overflowSelect.SetSelected("内側に収める (インセット)")
	sw.thumbFitSelect.SetSelected("サムネイル幅に合わせて縮小 (全体表示)")
	sw.badgePosVSelect.SetSelected("下部")
	sw.badgePosHSelect.SetSelected("左側")
	sw.badgeLabelLowEntry.SetText("最安")
	sw.badgeColorLowEntry.SetText("#E11D48")
	sw.badgeColorLowEntry.swatch.Tapped(&fyne.PointEvent{})
	if len(sw.win.Canvas().Overlays().List()) == 0 {
		t.Fatalf("expected color picker dialog overlay when tapping color swatch")
	}
	sw.win.Canvas().Overlays().Remove(sw.win.Canvas().Overlays().Top())
	sw.applyStyleUIToActiveList()
	if sw.activeList().Style.Columns != 2 || sw.activeList().Style.ThumbFit != "fit_width" || sw.activeList().Style.BadgeStyle.PosV != "bottom" || sw.activeList().Style.BadgeStyle.PosH != "left" || sw.activeList().Style.BadgeStyle.Labels.Lowest != "最安" || sw.activeList().Style.BadgeStyle.Colors.Lowest != "#E11D48" {
		t.Fatalf("unexpected showcase style after UI edits: %+v", sw.activeList().Style)
	}
	// Verify per-color reset button restores default HEX color
	sw.badgeColorLowEntry.resetBtn.OnTapped()
	if got := sw.badgeColorLowEntry.Text(); got != "#128876" {
		t.Fatalf("expected reset button to restore default #128876, got %q", got)
	}

	// Verify global status badge visibility checkboxes (default all shown)
	if !sw.badgeShowJPCheck.Checked || !sw.badgeShowLowCheck.Checked || !sw.badgeShowCustomCheck.Checked {
		t.Fatalf("expected all status badge visibility checks checked by default")
	}
	sw.badgeShowLowCheck.SetChecked(false)
	sw.applyStyleUIToActiveList()
	if !sw.activeList().Style.BadgeStyle.Hidden.Lowest || sw.activeList().Style.BadgeStyle.Hidden.Japanese {
		t.Fatalf("unexpected BadgeStyle.Hidden state: %+v", sw.activeList().Style.BadgeStyle.Hidden)
	}

	// Verify right-click context menu shows at most the 5 most recently created/updated lists
	baseTime := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	mkList := func(name string, mins int) *showcase.NamedList {
		nl := showcase.NewNamedList(name)
		nl.CreatedAt = baseTime.Add(time.Duration(mins) * time.Minute)
		nl.UpdatedAt = nl.CreatedAt
		return nl
	}
	lOld := mkList("Oldest", 1)
	l2 := mkList("L2", 2)
	l3 := mkList("L3", 3)
	l4 := mkList("L4", 4)
	l5 := mkList("L5", 5)
	lNewest := mkList("Newest", 10)
	// Simulate L2 being updated most recently so it jumps to the top
	l2.UpdatedAt = baseTime.Add(20 * time.Minute)

	appUI.listStore = &showcase.Store{
		Lists: []*showcase.NamedList{lOld, l2, l3, l4, l5, lNewest},
	}
	menuLarge := appUI.buildGameRowContextMenu(steam.GameItem{AppID: 555, Name: "テストRPG"})
	var quickLabels []string
	for _, mi := range menuLarge.Items {
		if strings.HasSuffix(mi.Label, "へすぐ追加") {
			quickLabels = append(quickLabels, mi.Label)
		}
	}
	if len(quickLabels) != 5 {
		t.Fatalf("expected at most 5 recent lists in context menu, got %d: %v", len(quickLabels), quickLabels)
	}
	if quickLabels[0] != "「L2」へすぐ追加" || quickLabels[1] != "「Newest」へすぐ追加" {
		t.Fatalf("expected most recently updated lists first, got %v", quickLabels)
	}
	for _, lbl := range quickLabels {
		if lbl == "「Oldest」へすぐ追加" {
			t.Fatalf("did not expect 6th oldest list in context menu: %v", quickLabels)
		}
	}

	// Verify tag dropdown options & imeSelectEntry
	tags := appUI.resolveGameTagNames(steam.GameItem{TagIDs: []int{4434, 1716, 3964}})
	if len(tags) != 3 || tags[0] != "JRPG" || tags[1] != "ローグライク" {
		t.Fatalf("unexpected resolved game tags: %v", tags)
	}
	selEnt := newIMESelectEntry(sw.win, tags)
	selEnt.SetText("カスタムタグ")
	selEnt.FocusGained()
	selEnt.TypedRune('あ')
	selEnt.FocusLost()
	if dir := defaultDocumentsDir(); dir == "" {
		t.Fatalf("expected non-empty defaultDocumentsDir")
	}

	// Regression test: scroll Tab 1 editor all the way to the bottom, then tap Tab 2 & Tab 3
	// via real canvas coordinates to ensure scrolled-out widgets never steal tab bar clicks.
	sw.win.Resize(fyne.NewSize(1400, 800))
	sw.tab1Scroll.ScrollToBottom()
	tab2Pos := a.Driver().AbsolutePositionForObject(sw.tabButtons[1])
	tab2Sz := sw.tabButtons[1].Size()
	test.TapCanvas(sw.win.Canvas(), fyne.NewPos(tab2Pos.X+tab2Sz.Width/2, tab2Pos.Y+tab2Sz.Height/2))
	if sw.activeTabIdx != 1 {
		t.Fatalf("expected tab switch to index 1 after scrolling Tab 1 to bottom, got %d", sw.activeTabIdx)
	}
	tab3Pos := a.Driver().AbsolutePositionForObject(sw.tabButtons[2])
	tab3Sz := sw.tabButtons[2].Size()
	test.TapCanvas(sw.win.Canvas(), fyne.NewPos(tab3Pos.X+tab3Sz.Width/2, tab3Pos.Y+tab3Sz.Height/2))
	if sw.activeTabIdx != 2 {
		t.Fatalf("expected tab switch to index 2 after tapping Tab 3, got %d", sw.activeTabIdx)
	}

	// Verify refresh price alert dialog opens cleanly with confirmation & checkbox
	sw.promptRefreshListPrices()
	if len(sw.win.Canvas().Overlays().List()) == 0 {
		t.Fatalf("expected confirmation alert overlay from promptRefreshListPrices")
	}
	sw.win.Canvas().Overlays().Remove(sw.win.Canvas().Overlays().Top())
}

func TestApplyRefreshedPriceAndBadges(t *testing.T) {
	orig := showcase.ListItem{
		AppID:           555,
		Title:           "テストRPG",
		PrimaryTags:     [2]string{"JRPG", "名作"},
		OriginalPrice:   "¥4,000",
		SalePrice:       "¥2,000",
		DiscountPercent: 50,
		Headline:        "ユーザー見出し",
		Body:            "ユーザー紹介文",
		Badges:          []string{"日本語対応", "最安値", "コントローラー対応", "神ゲー"},
	}

	// 1. Price-only refresh (updateBadges=false): sale changed to 75% off, badges untouched
	pOnly := orig
	latestSale := steam.GameItem{
		AppID:               555,
		FormattedOriginal:   "¥4,000",
		FormattedFinal:      "¥1,000",
		FinalPriceCents:     100000,
		DiscountPercent:     75,
		ControllerSupported: true,
		VRSupported:         true,
	}
	hist := &steam.PriceHistory{HasData: true, Currency: "JPY", LowestPriceYen: 1500, LowestDiscountPct: 62}
	applyRefreshedPriceAndBadges(&pOnly, latestSale, hist, nil, false)
	if pOnly.OriginalPrice != "¥4,000" || pOnly.SalePrice != "¥1,000" || pOnly.DiscountPercent != 75 {
		t.Fatalf("unexpected refreshed price (price-only): %+v", pOnly)
	}
	if pOnly.Headline != "ユーザー見出し" || pOnly.Body != "ユーザー紹介文" || pOnly.PrimaryTags[0] != "JRPG" {
		t.Fatalf("user-authored fields must be preserved: %+v", pOnly)
	}
	if len(pOnly.Badges) != len(orig.Badges) || pOnly.Badges[1] != "最安値" {
		t.Fatalf("badges must stay unchanged when updateBadges=false, got %v", pOnly.Badges)
	}

	// 2. Price + badges refresh (updateBadges=true) on new historical low: preserves 日本語対応 & custom 神ゲー, updates to 最安更新 + VR対応
	withBadges := orig
	applyRefreshedPriceAndBadges(&withBadges, latestSale, hist, nil, true)
	wantBadges := "日本語対応,最安更新,コントローラー対応,VR対応,神ゲー"
	if got := strings.Join(withBadges.Badges, ","); got != wantBadges {
		t.Fatalf("unexpected updated badges on new low: got %q, want %q", got, wantBadges)
	}

	// 3. Sale ended (DiscountPercent=0): OriginalPrice cleared, 最安値 removed, custom badge kept
	saleEnded := orig
	regularItem := steam.GameItem{
		AppID:           555,
		FormattedFinal:  "¥4,000",
		FinalPriceCents: 400000,
		DiscountPercent: 0,
	}
	applyRefreshedPriceAndBadges(&saleEnded, regularItem, hist, nil, true)
	if saleEnded.OriginalPrice != "" || saleEnded.SalePrice != "¥4,000" || saleEnded.DiscountPercent != 0 {
		t.Fatalf("expected regular price with empty OriginalPrice when sale ended: %+v", saleEnded)
	}
	if got := strings.Join(saleEnded.Badges, ","); got != "日本語対応,神ゲー" {
		t.Fatalf("expected 日本語対応 and custom badge preserved when sale ended, got %q", got)
	}
}

func TestExclusionDialogOwnedOnSaleModeAndNameSort(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	dataDir := t.TempDir()
	appUI := NewAppUI(a, dataDir)

	// 1. Default NSFW exclusion must be ON with 3 active rules
	if got := appUI.excludeBtn.Text; got != "除外(ON:3)" {
		t.Fatalf("expected default excludeBtn label '除外(ON:3)', got %q", got)
	}

	// Open the exclusion dialog via button tap and verify overlay opens cleanly
	appUI.excludeBtn.OnTapped()
	if len(appUI.Window().Canvas().Overlays().List()) == 0 {
		t.Fatalf("expected exclusion settings dialog overlay")
	}
	appUI.Window().Canvas().Overlays().Remove(appUI.Window().Canvas().Overlays().Top())

	// Populate already-fetched games including an NSFW item
	appUI.ownedSet = map[int]bool{10: true, 20: true}
	appUI.allGames = []classifiedGame{
		{
			Game: steam.GameItem{
				AppID:                20,
				Name:                 "Zelda-like Game",
				DiscountPercent:      40,
				ContentDescriptorIDs: []int{steam.ContentDescriptorAdultOnlySexual},
			},
			Origin: jpdev.Result{Origin: jpdev.OriginJP},
		},
		{
			Game: steam.GameItem{
				AppID:           10,
				Name:            "Alpha Adventure",
				DiscountPercent: 50,
			},
			Origin: jpdev.Result{Origin: jpdev.OriginForeign},
		},
	}
	appUI.applyFiltersAndSort()
	if len(appUI.filteredGames) != 2 {
		t.Fatalf("expected 2 initial items, got %d", len(appUI.filteredGames))
	}

	// 2. Saving exclusion config must NOT affect already-fetched results, but persists & marks dirty
	appUI.applyExclusionConfig(config.NSFWExclusionConfig{
		Configured: true,
		Enabled:    false,
	})
	if len(appUI.filteredGames) != 2 {
		t.Fatalf("saving exclusion config must not mutate already-fetched filteredGames, got %d", len(appUI.filteredGames))
	}
	if !appUI.searchConditionsDirty {
		t.Fatalf("expected searchConditionsDirty=true after saving exclusion config")
	}
	if got := appUI.excludeBtn.Text; got != "除外(OFF)" {
		t.Fatalf("expected excludeBtn label '除外(OFF)', got %q", got)
	}
	reloaded, err := config.Load(filepath.Join(dataDir, "config.json"))
	if err != nil || reloaded.NSFWExclusion.Enabled {
		t.Fatalf("expected Enabled=false persisted, got %+v err=%v", reloaded, err)
	}

	// 3. Steam load-order dropdown maps 名前順 -> SortAlphabetical (1) and 発売日(新着順) -> SortReleaseDate (40)
	appUI.steamSortSelect.SetSelected("名前順")
	if got := appUI.selectedSteamSort(); got != steam.SortAlphabetical {
		t.Fatalf("expected selectedSteamSort=%d for 名前順, got %d", steam.SortAlphabetical, got)
	}
	appUI.steamSortSelect.SetSelected("発売日(新着順)")
	if got := appUI.selectedSteamSort(); got != steam.SortReleaseDate {
		t.Fatalf("expected selectedSteamSort=%d for 発売日(新着順), got %d", steam.SortReleaseDate, got)
	}

	// 4. Owned view modes ignore hideOwnedCheck, and local sortSelect sorts alphabetically immediately
	appUI.viewModeSelect.Selected = viewModeOwnedOnSale
	appUI.sortSelect.SetSelected("名前順 (A→Z)")
	appUI.hideOwnedCheck.SetChecked(true)
	appUI.applyFiltersAndSort()
	if len(appUI.filteredGames) != 2 {
		t.Fatalf("expected 2 owned games visible even with hideOwnedCheck=true in owned mode, got %d", len(appUI.filteredGames))
	}
	if appUI.filteredGames[0].Game.Name != "Alpha Adventure" || appUI.filteredGames[1].Game.Name != "Zelda-like Game" {
		t.Fatalf("expected alphabetical ordering via local sortSelect, got [%s, %s]", appUI.filteredGames[0].Game.Name, appUI.filteredGames[1].Game.Name)
	}

	// 5. All 8 view modes, catalog scopes, discountSelect auto-disable, and Early Access filter
	appUI.viewModeSelect.SetSelected(viewModeReleased)
	if appUI.selectedCatalogScope() != steam.CatalogScopeReleased || !appUI.discountSelect.Disabled() {
		t.Fatalf("expected CatalogScopeReleased and disabled discountSelect for 発売中のゲーム")
	}
	appUI.viewModeSelect.SetSelected(viewModeComingSoon)
	if appUI.selectedCatalogScope() != steam.CatalogScopeComingSoon || !appUI.discountSelect.Disabled() {
		t.Fatalf("expected CatalogScopeComingSoon and disabled discountSelect for 近日登場（未発売のみ）")
	}
	appUI.viewModeSelect.SetSelected(viewModeAll)
	if appUI.selectedCatalogScope() != steam.CatalogScopeAll || !appUI.discountSelect.Disabled() {
		t.Fatalf("expected CatalogScopeAll and disabled discountSelect for すべて（未発売も）")
	}
	appUI.viewModeSelect.SetSelected(viewModeSales)
	if appUI.selectedCatalogScope() != steam.CatalogScopeSales || appUI.discountSelect.Disabled() {
		t.Fatalf("expected CatalogScopeSales and enabled discountSelect for セール一覧")
	}

	// Early Access filter combinations (wishlist local filtering check + server enum mapping)
	appUI.hideOwnedCheck.SetChecked(false)
	appUI.allGames[0].Game.IsEarlyAccess = true
	appUI.allGames[1].Game.IsEarlyAccess = false
	appUI.viewModeSelect.Selected = viewModeWishlistAll
	appUI.earlyAccessSelect.SetSelected("早期アクセスのみ")
	if appUI.selectedEarlyAccessFilter() != steam.EarlyAccessFilterOnly {
		t.Fatalf("expected EarlyAccessFilterOnly")
	}
	appUI.applyFiltersAndSort()
	if len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 20 {
		t.Fatalf("expected only early-access AppID 20, got %+v", appUI.filteredGames)
	}
	appUI.earlyAccessSelect.SetSelected("早期アクセス除外")
	if appUI.selectedEarlyAccessFilter() != steam.EarlyAccessFilterExclude {
		t.Fatalf("expected EarlyAccessFilterExclude")
	}
	appUI.applyFiltersAndSort()
	if len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 10 {
		t.Fatalf("expected only non-early-access AppID 10, got %+v", appUI.filteredGames)
	}
	appUI.earlyAccessSelect.SetSelected("すべて")
	appUI.viewModeSelect.Selected = viewModeOwnedOnSale

	// 5. Owned-on-sale pager enables next/loadMore while unscanned owned entries remain
	appUI.ownedEntriesCache = make([]steam.OwnedGameEntry, 200)
	appUI.ownedOnSaleCache = appUI.allGames
	appUI.ownedScanCursor = 100
	appUI.currentOffset = 0
	appUI.nextFetchOffset = 2
	appUI.updatePagerControls(false)
	if appUI.nextPageBtn.Disabled() || appUI.loadMoreBtn.Disabled() {
		t.Fatalf("expected next/loadMore enabled while ownedScanCursor < len(ownedEntriesCache)")
	}
	if !strings.Contains(appUI.pageLabel.Text, "所持200本中100本確認済") {
		t.Fatalf("unexpected owned pager label: %q", appUI.pageLabel.Text)
	}
}

func TestColorPickerBrightnessBar(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	w := a.NewWindow("color-picker-test")
	initial := parseUIHexColor("#128876", color.NRGBA{A: 255})
	_, st := buildColorPickerDialog(w, initial, nil)

	if st.currentHex() != "#128876" {
		t.Fatalf("expected initial hex #128876, got %s", st.currentHex())
	}
	origHue, origSat := st.hue, st.sat

	// Drag brightness slider darker (15%) -> color gets darker while preserving hue & saturation
	st.brightSlider.SetValue(15)
	darker := st.currentColor()
	if darker.R >= initial.R && darker.G >= initial.G && darker.B >= initial.B {
		t.Fatalf("expected darker color at 15%% brightness, got %+v vs initial %+v", darker, initial)
	}
	if st.hue != origHue || st.sat != origSat {
		t.Fatalf("expected hue/sat preserved when sliding brightness: got (%v,%v) want (%v,%v)", st.hue, st.sat, origHue, origSat)
	}

	// Drag brightness slider to 0% (black) then back up to 80% (light pastel) -> hue & saturation still intact!
	st.brightSlider.SetValue(0)
	if st.currentHex() != "#000000" {
		t.Fatalf("expected #000000 at 0%% brightness, got %s", st.currentHex())
	}
	st.brightSlider.SetValue(80)
	lighter := st.currentColor()
	if lighter.R <= initial.R || lighter.G <= initial.G || lighter.B <= initial.B {
		t.Fatalf("expected lighter color at 80%% brightness, got %+v vs initial %+v", lighter, initial)
	}
	if st.brightValLabel.Text != "80%" {
		t.Fatalf("expected brightValLabel '80%%', got %q", st.brightValLabel.Text)
	}

	// Tap brightness gradient bar directly at 50%
	st.brightBar.Resize(fyne.NewSize(200, 24))
	st.brightBar.Tapped(&fyne.PointEvent{Position: fyne.NewPos(100, 12)})
	if st.brightValLabel.Text != "50%" {
		t.Fatalf("expected 50%% after tapping midpoint of brightness bar, got %q", st.brightValLabel.Text)
	}
}

func TestPriceLowDropdownFilter(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	appUI := NewAppUI(a, t.TempDir())
	appUI.allGames = []classifiedGame{
		{Game: steam.GameItem{AppID: 1, Name: "MatchLow", FinalPriceCents: 100000, DiscountPercent: 50}},
		{Game: steam.GameItem{AppID: 2, Name: "NewRecord", FinalPriceCents: 80000, DiscountPercent: 60}},
		{Game: steam.GameItem{AppID: 3, Name: "AboveLow", FinalPriceCents: 150000, DiscountPercent: 25}},
		{Game: steam.GameItem{AppID: 4, Name: "NoHistory", FinalPriceCents: 90000, DiscountPercent: 40}},
	}
	appUI.steamCli.SetCachedPriceHistory(1, &steam.PriceHistory{AppID: 1, HasData: true, Currency: "JPY", LowestPriceYen: 1000})
	appUI.steamCli.SetCachedPriceHistory(2, &steam.PriceHistory{AppID: 2, HasData: true, Currency: "JPY", LowestPriceYen: 1000})
	appUI.steamCli.SetCachedPriceHistory(3, &steam.PriceHistory{AppID: 3, HasData: true, Currency: "JPY", LowestPriceYen: 1000})

	appUI.priceLowSelect.SetSelected("すべて")
	if len(appUI.filteredGames) != 4 {
		t.Fatalf("expected 4 items for すべて, got %d", len(appUI.filteredGames))
	}

	appUI.priceLowSelect.SetSelected("最安値のみ")
	if len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 1 {
		t.Fatalf("expected only AppID 1 for 最安値のみ, got %+v", appUI.filteredGames)
	}

	appUI.priceLowSelect.SetSelected("最安値更新のみ")
	if len(appUI.filteredGames) != 1 || appUI.filteredGames[0].Game.AppID != 2 {
		t.Fatalf("expected only AppID 2 for 最安値更新のみ, got %+v", appUI.filteredGames)
	}

	appUI.priceLowSelect.SetSelected("最安値＋更新")
	if len(appUI.filteredGames) != 2 || appUI.filteredGames[0].Game.AppID != 1 || appUI.filteredGames[1].Game.AppID != 2 {
		t.Fatalf("expected AppID 1 & 2 for 最安値＋更新, got %+v", appUI.filteredGames)
	}
}

func TestDetailVideoSaveButtonVisibilityAndImageLRUCache(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	appUI := NewAppUI(a, t.TempDir())
	appUI.setDetailMediaItems([]detailMediaItem{
		{ThumbURL: "https://example.invalid/header.jpg", FullURL: "https://example.invalid/header.jpg", IsVideo: false},
		{ThumbURL: "https://example.invalid/mv.jpg", IsVideo: true, Movie: steam.MovieItem{ID: 1, Name: "Trailer 1", MP4URL: "https://video.akamai.steamstatic.com/a.mp4"}},
	})
	if appUI.detailVideoActions.Visible() {
		t.Fatalf("expected video action buttons hidden when image is selected")
	}

	appUI.selectDetailMedia(1)
	if !appUI.detailVideoActions.Visible() {
		t.Fatalf("expected video action buttons visible when video is selected")
	}
	if appUI.detailSaveVideoBtn == nil || !strings.Contains(appUI.detailSaveVideoBtn.Text, "動画を保存") {
		t.Fatalf("expected video save button label, got %v", appUI.detailSaveVideoBtn)
	}

	appUI.selectDetailMedia(0)
	if appUI.detailVideoActions.Visible() {
		t.Fatalf("expected video action buttons hidden again after switching back to image")
	}

	// Verify byte-bounded LRU image cache evicts least-recently-used entries
	// Each 100x100 NRGBA = 40,000 bytes; cap at 90,000 bytes => keeps at most 2 images
	cache := newImageLRUCache(10, 90000)
	mkImg := func() image.Image { return image.NewNRGBA(image.Rect(0, 0, 100, 100)) }
	cache.Put("a", mkImg())
	cache.Put("b", mkImg())
	// Touch "a" so "b" becomes least-recently-used
	if _, ok := cache.Get("a"); !ok {
		t.Fatalf("expected cache hit for a")
	}
	cache.Put("c", mkImg())
	if cache.Len() != 2 || cache.TotalBytes() > 90000 {
		t.Fatalf("expected byte-bounded cache len=2 bytes<=90000, got len=%d bytes=%d", cache.Len(), cache.TotalBytes())
	}
	if _, ok := cache.Get("b"); ok {
		t.Fatalf("expected least-recently-used entry b to be evicted")
	}
	if _, ok := cache.Get("a"); !ok {
		t.Fatalf("expected recently touched entry a to remain cached")
	}

	// Verify oversized images are downscaled to max width
	wide := image.NewNRGBA(image.Rect(0, 0, 1920, 1080))
	shrunk := downscaleImageToMaxWidth(wide, maxCachedImageWidth)
	if shrunk.Bounds().Dx() != maxCachedImageWidth || shrunk.Bounds().Dy() != 405 {
		t.Fatalf("expected 1920x1080 downscaled to %dx405, got %v", maxCachedImageWidth, shrunk.Bounds())
	}
	if estimateImageBytes(shrunk) >= estimateImageBytes(wide)/5 {
		t.Fatalf("expected >80%% memory savings from downscaling: shrunk=%d wide=%d", estimateImageBytes(shrunk), estimateImageBytes(wide))
	}
}

func TestSearchRowFitsSingleLineAndRemainsShrinkable(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	appUI := NewAppUI(a, t.TempDir())
	// Simulate loading a very long Japanese tag option into tagSelect
	appUI.tagSelect.Options = append(appUI.tagSelect.Options, "2Dプラットフォームアクションアドベンチャー")
	appUI.tagSelect.Refresh()

	// Verify single-line fit even at 1340px (giving >120px margin at 1460px initial width for Windows CJK font metrics)
	appUI.Window().Resize(fyne.NewSize(1340, 880))

	// Find searchConditionFlow and instantFilterFlow inside root border's top VBox
	root, ok := appUI.Window().Content().(*fyne.Container)
	if !ok || len(root.Objects) < 2 {
		t.Fatalf("unexpected root container")
	}
	var topBox *fyne.Container
	for _, obj := range root.Objects {
		if c, ok := obj.(*fyne.Container); ok && len(c.Objects) >= 4 {
			topBox = c
			break
		}
	}
	if topBox == nil {
		t.Fatalf("could not locate topBox")
	}
	searchFlow, ok := topBox.Objects[0].(*fyne.Container)
	if !ok {
		t.Fatalf("expected searchConditionFlow at topBox.Objects[0]")
	}
	filterFlow, ok := topBox.Objects[3].(*fyne.Container)
	if !ok {
		t.Fatalf("expected instantFilterFlow at topBox.Objects[3]")
	}

	// 1. At initial 1400px width, every child in searchConditionFlow and instantFilterFlow must be on 1 line (Y == 0)
	for i, child := range searchFlow.Objects {
		if child.Position().Y != 0 {
			t.Fatalf("searchConditionFlow child %d wrapped onto a second line at 1400px (pos=%v, size=%v)", i, child.Position(), child.Size())
		}
	}
	for i, child := range filterFlow.Objects {
		if child.Position().Y != 0 {
			t.Fatalf("instantFilterFlow child %d wrapped onto a second line at 1400px (pos=%v, size=%v)", i, child.Position(), child.Size())
		}
	}

	// 2. After widening to 1800px, MinSize().Width must stay small (< 400px) so the window can still be shrunk!
	appUI.Window().Resize(fyne.NewSize(1800, 880))
	if minW := searchFlow.MinSize().Width; minW >= 400 {
		t.Fatalf("searchConditionFlow MinSize().Width=%v is too wide after widening; window cannot shrink", minW)
	}
	if minW := filterFlow.MinSize().Width; minW >= 400 {
		t.Fatalf("instantFilterFlow MinSize().Width=%v is too wide after widening; window cannot shrink", minW)
	}
	if winMinW := appUI.Window().Content().MinSize().Width; winMinW >= 1200 {
		t.Fatalf("window content MinSize().Width=%v blocks shrinking below 1200px", winMinW)
	}
}
