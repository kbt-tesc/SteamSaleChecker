package ui

import (
	"path/filepath"
	"testing"

	"fyne.io/fyne/v2/test"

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
}
