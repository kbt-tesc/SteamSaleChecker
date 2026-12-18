package ui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"steam-sale-checker/internal/config"
	"steam-sale-checker/internal/jpdev"
	"steam-sale-checker/internal/showcase"
	"steam-sale-checker/internal/steam"
)

const (
	viewModeSales          = "セール一覧"
	viewModeWishlistOnSale = "ウィッシュリスト（セール）"
	viewModeWishlistAll    = "ウィッシュリスト（全件）"
	viewModeOwnedOnSale    = "所持ゲーム（セール）"
	viewModeOwnedAll       = "所持ゲーム（全件）"
	viewModeReleased       = "発売中のゲーム"
	viewModeComingSoon     = "近日登場（未発売のみ）"
	viewModeAll            = "すべて（未発売も）"
)

type classifiedGame struct {
	Game   steam.GameItem
	Origin jpdev.Result
}

type detailMediaItem struct {
	ThumbURL string
	FullURL  string
	IsVideo  bool
	Movie    steam.MovieItem
}

// badgeBox renders a compact rounded pill badge with custom background and text colors.
type badgeBox struct {
	bg   *canvas.Rectangle
	text *canvas.Text
	root *fyne.Container
}

func newBadgeBox(initial string, textSize float32, bgCol, fgCol color.Color, minW float32) *badgeBox {
	bg := canvas.NewRectangle(bgCol)
	bg.CornerRadius = 5
	if minW > 0 {
		bg.SetMinSize(fyne.NewSize(minW, textSize+10))
	}

	txt := canvas.NewText(initial, fgCol)
	txt.TextSize = textSize
	txt.TextStyle = fyne.TextStyle{Bold: true}
	txt.Alignment = fyne.TextAlignCenter

	padded := container.New(layout.NewCustomPaddedLayout(3, 3, 8, 8), txt)
	root := container.NewStack(bg, container.NewCenter(padded))
	return &badgeBox{bg: bg, text: txt, root: root}
}

func (b *badgeBox) Set(label string, bgCol, fgCol color.Color) {
	b.text.Text = label
	b.text.Color = fgCol
	b.bg.FillColor = bgCol
	b.bg.Refresh()
	b.text.Refresh()
}

// strikePrice renders a muted original price with a crisp horizontal strikethrough line.
type strikePrice struct {
	text *canvas.Text
	line *canvas.Line
	root *fyne.Container
}

func newStrikePrice(textSize float32, col color.Color) *strikePrice {
	txt := canvas.NewText("", col)
	txt.TextSize = textSize

	line := canvas.NewLine(col)
	line.StrokeWidth = 1.4

	lineOverlay := container.NewVBox(layout.NewSpacer(), line, layout.NewSpacer())
	root := container.NewStack(txt, lineOverlay)
	return &strikePrice{text: txt, line: line, root: root}
}

func (s *strikePrice) Set(price string, col color.Color) {
	s.text.Text = price
	s.text.Color = col
	s.line.StrokeColor = col
	if price == "" {
		s.line.Hide()
	} else {
		s.line.Show()
	}
	s.text.Refresh()
	s.line.Refresh()
}

// listRowRefs holds typed widget references for each recycled row in the game list.
type listRowRefs struct {
	itemIdx       int
	card          *cardSurface
	thumb         *canvas.Image
	titleRT       *widget.RichText
	titleSeg      *widget.TextSegment
	discountBox   *badgeBox
	origPrice     *strikePrice
	arrowTxt      *canvas.Text
	finalPrice    *canvas.Text
	histLowBadge  *badgeBox
	histLowTxt    *canvas.Text
	reviewTxt     *canvas.Text
	originBadge   *badgeBox
	wishlistBadge *badgeBox
	ownedBadge    *badgeBox
	devLabel      *widget.Label
	reasonLabel   *widget.Label
}

// AppUI manages the Fyne GUI state and interactions.
type AppUI struct {
	fyneApp    fyne.App
	window     fyne.Window
	themeObj   *JapaneseTheme
	steamCli   *steam.Client
	classifier *jpdev.Classifier

	// Persisted user configuration & named showcase lists
	cfgMu       sync.Mutex
	configPath  string
	cfg         *config.Config
	listsPath   string
	listStore   *showcase.Store
	showcaseWin *showcaseWindow

	// User library / wishlist state
	userMu            sync.RWMutex
	ownedSet          map[int]bool
	wishlistSet       map[int]bool
	wishlistEntries   []steam.WishlistEntry
	ownedEntriesCache     []steam.OwnedGameEntry
	ownedOnSaleCache      []classifiedGame
	ownedScanCursor       int
	searchConditionsDirty bool

	// Catalog state
	tags          []steam.Tag
	tagNameByID   map[int]string
	tagIDByName   map[string]int
	tagIDByOption map[string]int

	allGames        []classifiedGame
	filteredGames   []classifiedGame
	totalMatching   int
	currentOffset   int
	nextFetchOffset int
	activeSearch    string
	selectedIdx     int
	initialLoaded   bool

	// Image cache (byte- and count-bounded LRU cache for thumbnails/previews)
	imgMu       sync.RWMutex
	imgCache    *imageLRUCache
	imgInFlight map[string]bool
	imgSem      chan struct{}
	placeholder image.Image

	// Row references keyed by template root object
	rowRefs map[fyne.CanvasObject]*listRowRefs

	// Top Controls — Row 1 (Search Conditions: applied on Search / Refresh)
	viewModeSelect    *widget.Select
	earlyAccessSelect *widget.Select
	tagSelect         *widget.Select
	controllerSelect  *widget.Select
	vrSelect          *widget.Select
	discountSelect    *widget.Select
	steamSortSelect   *widget.Select
	countSelect       *widget.Select
	searchEntry       *imeEntry
	searchBtn         *widget.Button
	clearSearchBtn    *widget.Button
	excludeBtn        *widget.Button
	fetchBtn          *widget.Button
	wikidataBtn       *widget.Button
	showcaseBtn       *widget.Button
	accountBtn        *widget.Button
	themeToggleBtn    *widget.Button

	// Top Controls — Row 2 (Instant Local Filters: applied immediately without network)
	originSelect      *widget.Select
	maxPriceSelect    *widget.Select
	priceLowSelect    *widget.Select
	minReviewSelect   *widget.Select
	sortSelect        *widget.Select
	hideOwnedCheck    *widget.Check
	wishlistOnlyCheck *widget.Check

	statusLabel *widget.Label
	statsLabel  *widget.Label
	progressBar *widget.ProgressBarInfinite

	// Left Pane + Pager
	gameList     *widget.List
	firstPageBtn *widget.Button
	prevPageBtn  *widget.Button
	nextPageBtn  *widget.Button
	loadMoreBtn  *widget.Button
	pageLabel    *widget.Label

	// Right Detail Pane
	detailPreview      *tappablePreview
	detailVideoActions *fyne.Container
	detailPlayVideoBtn *widget.Button
	detailSaveVideoBtn *widget.Button
	savingVideo        bool
	detailMedia        []detailMediaItem
	detailMediaIdx   int
	detailAppIDShown int
	detailThumbsBox  *fyne.Container
	detailThumbs     []*tappableThumb
	detailTitleRT    *widget.RichText
	detailTitleSeg   *widget.TextSegment
	detailMetaRow    *widget.Label
	detailUserFlags  *widget.Label
	detailPriceCard    *cardSurface
	detailDiscount     *badgeBox
	detailOrigPrice    *strikePrice
	detailArrow        *canvas.Text
	detailFinalPrice   *canvas.Text
	detailPriceRow     *fyne.Container
	detailHistLowBadge *badgeBox
	detailHistLowLabel *widget.Label
	detailSaleEnd      *widget.Label
	detailDeckBadge    *badgeBox
	detailCtrlBadge    *badgeBox
	detailVRBadge      *badgeBox
	detailOriginCard *cardSurface
	detailOrigin     *widget.Label
	detailDev        *widget.Label
	detailPub        *widget.Label
	detailReviews    *canvas.Text
	detailTagChips   *fyne.Container
	detailDescStatus *widget.Label
	detailDesc       *jpRichDesc
	lightboxImg      *canvas.Image
	lightboxURL      string
	openStoreBtn   *widget.Button
	openClientBtn  *widget.Button
	openSteamDBBtn *widget.Button
	copyURLBtn     *widget.Button
	copyTitleBtn   *widget.Button
	copyDevBtn     *widget.Button
	copyPubBtn     *widget.Button
	addToListBtn   *widget.Button
	markJPBtn        *widget.Button
	markForeignBtn   *widget.Button
	clearMarkBtn     *widget.Button
}

var (
	// Iconic Steam sale discount green palette (high contrast in both Light and Dark mode)
	steamDiscountBg = color.NRGBA{R: 76, G: 107, B: 34, A: 255}  // #4C6B22
	steamDiscountFg = color.NRGBA{R: 190, G: 238, B: 17, A: 255} // #BEEE11
	normalPriceBg   = color.NRGBA{R: 84, G: 92, B: 104, A: 255}

	// Developer origin, Steam Deck & user status badge colors
	originJPBg      = color.NRGBA{R: 198, G: 44, B: 56, A: 255}
	originForeignBg = color.NRGBA{R: 62, G: 84, B: 104, A: 255}
	originUnknownBg = color.NRGBA{R: 108, G: 112, B: 120, A: 255}
	wishlistBadgeBg = color.NRGBA{R: 204, G: 138, B: 0, A: 255}
	ownedBadgeBg    = color.NRGBA{R: 38, G: 118, B: 132, A: 255}
	deckVerifiedBg  = color.NRGBA{R: 46, G: 125, B: 50, A: 255}
	deckPlayableBg  = color.NRGBA{R: 180, G: 120, B: 18, A: 255}
	hwBadgeBg       = color.NRGBA{R: 54, G: 84, B: 118, A: 255}
	histLowNewBg    = color.NRGBA{R: 196, G: 112, B: 0, A: 255}
	histLowMatchBg  = color.NRGBA{R: 22, G: 132, B: 112, A: 255}
	badgeWhiteFg    = color.NRGBA{R: 250, G: 252, B: 255, A: 255}
)

// NewAppUI constructs the main window and loads saved configuration.
func NewAppUI(a fyne.App, dataDir string, th ...*JapaneseTheme) *AppUI {
	cfgPath := filepath.Join(dataDir, "config.json")
	cfg, err := config.Load(cfgPath)
	if err != nil || cfg == nil {
		cfg = &config.Config{Theme: "dark"}
	}

	listsPath := filepath.Join(dataDir, "lists.json")
	listStore, err := showcase.LoadStore(listsPath)
	if err != nil || listStore == nil {
		listStore = &showcase.Store{}
	}

	var themeObj *JapaneseTheme
	if len(th) > 0 && th[0] != nil {
		themeObj = th[0]
	} else {
		themeObj = NewJapaneseThemeWithMode(cfg.Theme != "light")
	}
	themeObj.SetDark(cfg.Theme != "light")
	a.Settings().SetTheme(themeObj)

	w := a.NewWindow("Steam セールチェッカー (日本デベロッパー対応)")
	w.Resize(fyne.NewSize(1460, 880))

	u := &AppUI{
		fyneApp:       a,
		window:        w,
		themeObj:      themeObj,
		steamCli:      steam.NewClient(),
		classifier:    jpdev.NewClassifier(dataDir),
		configPath:    cfgPath,
		cfg:           cfg,
		listsPath:     listsPath,
		listStore:     listStore,
		ownedSet:      make(map[int]bool),
		wishlistSet:   make(map[int]bool),
		tagNameByID:   make(map[int]string),
		tagIDByName:   make(map[string]int),
		tagIDByOption: make(map[string]int),
		selectedIdx:   -1,
		imgCache:      newImageLRUCache(maxCachedImages, maxCachedImageBytes),
		imgInFlight:   make(map[string]bool),
		imgSem:        make(chan struct{}, 6),
		placeholder:   makePlaceholderImage(196, 78),
		rowRefs:       make(map[fyne.CanvasObject]*listRowRefs),
	}

	u.buildLayout()
	u.registerShortcuts()
	u.updateAccountButtonLabel()
	u.updateThemeButtonLabel()
	u.updateStatsLabel()

	steam.ConfigureTrailerWindowSize(cfg.TrailerWidth, cfg.TrailerHeight, func(w, h int) {
		u.cfgMu.Lock()
		u.cfg.TrailerWidth = w
		u.cfg.TrailerHeight = h
		_ = config.Save(u.configPath, u.cfg)
		u.cfgMu.Unlock()
	})

	// Start initial background fetch only after Fyne's event loop has started.
	a.Lifecycle().SetOnStarted(func() {
		go u.initialLoad()
	})

	return u
}

// Window returns the primary Fyne window.
func (u *AppUI) Window() fyne.Window {
	return u.window
}

func (u *AppUI) isDark() bool {
	return u.themeObj == nil || u.themeObj.IsDark()
}

func (u *AppUI) cardColors() (bg, border color.Color) {
	if u.isDark() {
		return color.NRGBA{R: 28, G: 38, B: 50, A: 255}, color.NRGBA{R: 46, G: 64, B: 84, A: 255}
	}
	return color.NRGBA{R: 255, G: 255, B: 255, A: 255}, color.NRGBA{R: 214, G: 224, B: 236, A: 255}
}

func (u *AppUI) salePriceColor() color.Color {
	if !u.isDark() {
		return color.NRGBA{R: 0, G: 96, B: 176, A: 255}
	}
	return color.NRGBA{R: 118, G: 214, B: 255, A: 255}
}

func (u *AppUI) mutedTextColor() color.Color {
	if !u.isDark() {
		return color.NRGBA{R: 100, G: 112, B: 126, A: 255}
	}
	return color.NRGBA{R: 152, G: 168, B: 184, A: 255}
}

func (u *AppUI) reviewColor(percent int) color.Color {
	switch {
	case percent >= 80:
		if u.isDark() {
			return color.NRGBA{R: 102, G: 192, B: 244, A: 255} // Steam Positive Blue
		}
		return color.NRGBA{R: 12, G: 116, B: 184, A: 255}
	case percent >= 70:
		if u.isDark() {
			return color.NRGBA{R: 145, G: 190, B: 215, A: 255}
		}
		return color.NRGBA{R: 48, G: 120, B: 160, A: 255}
	case percent >= 40:
		if u.isDark() {
			return color.NRGBA{R: 214, G: 174, B: 96, A: 255} // Mixed Amber
		}
		return color.NRGBA{R: 176, G: 118, B: 16, A: 255}
	default:
		return color.NRGBA{R: 216, G: 96, B: 88, A: 255} // Negative Red
	}
}

func originBadgeColors(o jpdev.Origin) (color.Color, color.Color) {
	switch o {
	case jpdev.OriginJP:
		return originJPBg, badgeWhiteFg
	case jpdev.OriginForeign:
		return originForeignBg, badgeWhiteFg
	default:
		return originUnknownBg, badgeWhiteFg
	}
}

func (u *AppUI) isWishlistMode() bool {
	if u.viewModeSelect == nil {
		return false
	}
	return u.viewModeSelect.Selected == viewModeWishlistOnSale || u.viewModeSelect.Selected == viewModeWishlistAll
}

func (u *AppUI) isOwnedMode() bool {
	if u.viewModeSelect == nil {
		return false
	}
	return u.viewModeSelect.Selected == viewModeOwnedOnSale || u.viewModeSelect.Selected == viewModeOwnedAll
}

func (u *AppUI) isSaleMode() bool {
	if u.viewModeSelect == nil {
		return true
	}
	switch u.viewModeSelect.Selected {
	case viewModeSales, viewModeWishlistOnSale, viewModeOwnedOnSale:
		return true
	default:
		return false
	}
}

func (u *AppUI) syncDiscountSelectEnabled() {
	if u.discountSelect == nil {
		return
	}
	if u.isSaleMode() {
		u.discountSelect.Enable()
	} else {
		u.discountSelect.Disable()
	}
}

func (u *AppUI) markSearchConditionsDirty() {
	u.searchConditionsDirty = true
	if u.searchBtn != nil {
		u.searchBtn.SetText("検索 ●")
	}
	if u.statusLabel != nil {
		u.statusLabel.SetText("検索条件を変更しました（「検索」ボタンまたは Enter で反映）")
	}
}

func (u *AppUI) clearSearchConditionsDirty() {
	u.searchConditionsDirty = false
	if u.searchBtn != nil {
		u.searchBtn.SetText("検索")
	}
}

func (u *AppUI) contentExclusionFromConfig() steam.ContentExclusion {
	u.cfgMu.Lock()
	c := u.cfg.NSFWExclusion
	u.cfgMu.Unlock()
	return steam.ContentExclusion{
		Enabled:                c.Enabled,
		ExcludeAdultOnly:       c.ExcludeAdultOnly,
		ExcludeFrequentNudity:  c.ExcludeFrequentNudity,
		ExcludeSomeNudity:      c.ExcludeSomeNudity,
		ExcludeViolenceGore:    c.ExcludeViolenceGore,
		ExcludeGeneralMature:   c.ExcludeGeneralMature,
		ExcludeHentaiNSFWTag:   c.ExcludeHentaiNSFWTag,
		ExcludeSexualNudityTag: c.ExcludeSexualNudityTag,
	}
}

func (u *AppUI) updateExcludeButtonLabel() {
	if u.excludeBtn == nil {
		return
	}
	ex := u.contentExclusionFromConfig()
	if n := ex.ActiveRuleCount(); n > 0 {
		u.excludeBtn.SetText(fmt.Sprintf("除外(ON:%d)", n))
	} else {
		u.excludeBtn.SetText("除外(OFF)")
	}
}

func (u *AppUI) isOwned(appID int) bool {
	u.userMu.RLock()
	defer u.userMu.RUnlock()
	return u.ownedSet[appID]
}

func (u *AppUI) isWishlisted(appID int) bool {
	u.userMu.RLock()
	defer u.userMu.RUnlock()
	return u.wishlistSet[appID]
}

func (u *AppUI) registerShortcuts() {
	// Ctrl+F -> focus search box
	u.window.Canvas().AddShortcut(&desktop.CustomShortcut{
		KeyName:  fyne.KeyF,
		Modifier: fyne.KeyModifierControl,
	}, func(_ fyne.Shortcut) {
		u.window.Canvas().Focus(u.searchEntry)
	})

	// Ctrl+R -> refresh current view
	u.window.Canvas().AddShortcut(&desktop.CustomShortcut{
		KeyName:  fyne.KeyR,
		Modifier: fyne.KeyModifierControl,
	}, func(_ fyne.Shortcut) {
		go u.fetchCurrentView(u.currentOffset, false)
	})
}

func (u *AppUI) buildLayout() {
	// Row 1: Search Conditions (applied in batch when clicking Search / Refresh; changing dropdowns does NOT trigger network)
	u.viewModeSelect = widget.NewSelect(
		[]string{
			viewModeSales,
			viewModeWishlistOnSale,
			viewModeWishlistAll,
			viewModeOwnedOnSale,
			viewModeOwnedAll,
			viewModeReleased,
			viewModeComingSoon,
			viewModeAll,
		},
		nil,
	)
	u.viewModeSelect.SetSelected(viewModeSales)

	u.earlyAccessSelect = widget.NewSelect(
		[]string{"すべて", "早期アクセスのみ", "早期アクセス除外"},
		nil,
	)
	u.earlyAccessSelect.SetSelected("すべて")

	u.tagSelect = widget.NewSelect([]string{"(すべてのタグ)"}, nil)
	u.tagSelect.SetSelected("(すべてのタグ)")

	u.controllerSelect = widget.NewSelect(
		[]string{"すべて", "フルコントローラー", "コントローラー対応"},
		nil,
	)
	u.controllerSelect.SetSelected("すべて")

	u.vrSelect = widget.NewSelect(
		[]string{"すべて", "VR対応", "VR専用"},
		nil,
	)
	u.vrSelect.SetSelected("すべて")

	u.discountSelect = widget.NewSelect(
		[]string{"1%以上", "20%以上", "30%以上", "50%以上", "70%以上", "80%以上", "90%以上"},
		nil,
	)
	u.discountSelect.SetSelected("1%以上")

	u.steamSortSelect = widget.NewSelect(
		[]string{
			"人気順",
			"トップセラー",
			"新着トレンド",
			"発売日(新着順)",
			"名前順",
		},
		nil,
	)
	u.steamSortSelect.SetSelected("人気順")

	u.countSelect = widget.NewSelect([]string{"50件", "100件", "200件", "500件"}, nil)
	u.countSelect.SetSelected("100件")

	// Row 2: Instant Local Filters (applied immediately to fetched results without network calls)
	u.originSelect = widget.NewSelect(
		[]string{"すべて", "日本開発のみ", "海外開発のみ", "未判定のみ", "日本＋未判定"},
		nil,
	)
	u.originSelect.SetSelected("すべて")

	u.maxPriceSelect = widget.NewSelect(
		[]string{"価格すべて", "¥500以下", "¥1,000以下", "¥2,000以下", "¥3,000以下", "¥5,000以下"},
		nil,
	)
	u.maxPriceSelect.SetSelected("価格すべて")

	u.priceLowSelect = widget.NewSelect(
		[]string{"すべて", "最安値のみ", "最安値更新のみ", "最安値＋更新"},
		nil,
	)
	u.priceLowSelect.SetSelected("すべて")

	u.minReviewSelect = widget.NewSelect(
		[]string{"評価すべて", "好評以上(70%+)", "非常に好評(80%+)", "圧倒的(95%+)"},
		nil,
	)
	u.minReviewSelect.SetSelected("評価すべて")

	u.sortSelect = widget.NewSelect(
		[]string{
			"取得順のまま",
			"ウィッシュリスト優先",
			"値引き率が高い順",
			"価格が安い順",
			"レビュー評価順",
			"名前順 (A→Z)",
		},
		nil,
	)
	u.sortSelect.SetSelected("取得順のまま")

	// Search input + action buttons
	u.searchEntry = newIMEEntry(u.window)
	u.searchEntry.SetPlaceHolder("タイトル / 開発元 / タグ名 (例: ローグライク, ドット絵 ホラー) → 検索 or Enter (Ctrl+F)")
	u.searchEntry.OnSubmitted = func(_ string) {
		u.triggerSearch()
	}

	u.searchBtn = widget.NewButtonWithIcon("検索", theme.SearchIcon(), func() {
		u.triggerSearch()
	})
	u.searchBtn.Importance = widget.HighImportance

	u.clearSearchBtn = widget.NewButton("クリア", func() {
		u.clearSearch()
	})

	u.excludeBtn = widget.NewButton("", func() {
		u.showExclusionSettingsDialog()
	})
	u.updateExcludeButtonLabel()

	u.hideOwnedCheck = widget.NewCheck("所持済みを隠す", nil)
	u.hideOwnedCheck.SetChecked(u.cfg.HideOwned)

	u.wishlistOnlyCheck = widget.NewCheck("★WLのみ", nil)

	u.fetchBtn = widget.NewButtonWithIcon("更新", theme.ViewRefreshIcon(), func() {
		u.clearSearchConditionsDirty()
		go u.fetchCurrentView(0, false)
	})

	u.wikidataBtn = widget.NewButtonWithIcon("WD更新", theme.DownloadIcon(), func() {
		go u.syncWikidata()
	})

	u.showcaseBtn = widget.NewButtonWithIcon("まとめ画像", theme.MediaPhotoIcon(), func() {
		u.openShowcaseWindow()
	})

	u.accountBtn = widget.NewButtonWithIcon("Steam連携", theme.SettingsIcon(), func() {
		u.showAccountSettingsDialog()
	})

	u.themeToggleBtn = widget.NewButton("ライト", func() {
		u.toggleTheme()
	})

	u.progressBar = widget.NewProgressBarInfinite()
	u.progressBar.Hide()

	searchCondLbl := widget.NewLabelWithStyle("検索:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	searchConditionFlow := container.New(newFlowWrapLayout(4, 4, 1440),
		searchCondLbl,
		container.NewHBox(widget.NewLabel("表示:"), wrapCompactSelect(u.viewModeSelect, 160)),
		container.NewHBox(widget.NewLabel("早期:"), wrapCompactSelect(u.earlyAccessSelect, 120)),
		container.NewHBox(widget.NewLabel("タグ:"), wrapCompactSelect(u.tagSelect, 130)),
		container.NewHBox(widget.NewLabel("操作:"), wrapCompactSelect(u.controllerSelect, 132)),
		container.NewHBox(widget.NewLabel("VR:"), wrapCompactSelect(u.vrSelect, 76)),
		container.NewHBox(widget.NewLabel("割引:"), wrapCompactSelect(u.discountSelect, 84)),
		container.NewHBox(widget.NewLabel("順:"), wrapCompactSelect(u.steamSortSelect, 114)),
		container.NewHBox(widget.NewLabel("件数:"), wrapCompactSelect(u.countSelect, 76)),
	)

	searchBarRight := container.NewHBox(
		u.searchBtn,
		u.clearSearchBtn,
		u.excludeBtn,
		u.fetchBtn,
		u.wikidataBtn,
		u.showcaseBtn,
		u.accountBtn,
		u.themeToggleBtn,
	)
	searchBarRow := container.NewBorder(nil, nil, nil, searchBarRight, u.searchEntry)

	localFilterLbl := widget.NewLabelWithStyle("絞込:", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	instantFilterFlow := container.New(newFlowWrapLayout(8, 4, 1380),
		localFilterLbl,
		container.NewHBox(widget.NewLabel("開発元:"), wrapCompactSelect(u.originSelect, 120)),
		container.NewHBox(widget.NewLabel("上限:"), wrapCompactSelect(u.maxPriceSelect, 106)),
		container.NewHBox(widget.NewLabel("価格:"), wrapCompactSelect(u.priceLowSelect, 126)),
		container.NewHBox(widget.NewLabel("評価:"), wrapCompactSelect(u.minReviewSelect, 146)),
		container.NewHBox(widget.NewLabel("並び:"), wrapCompactSelect(u.sortSelect, 148)),
		u.hideOwnedCheck,
		u.wishlistOnlyCheck,
	)

	u.statsLabel = widget.NewLabel("読み込み待機中...")
	u.statusLabel = widget.NewLabel("準備中...")

	topBox := container.NewVBox(
		searchConditionFlow,
		searchBarRow,
		widget.NewSeparator(),
		instantFilterFlow,
		widget.NewSeparator(),
		container.NewBorder(nil, nil, u.statsLabel, u.statusLabel, u.progressBar),
		widget.NewSeparator(),
	)

	// Left Pane: Card-Styled Game List
	u.gameList = widget.NewList(
		func() int { return len(u.filteredGames) },
		func() fyne.CanvasObject {
			img := canvas.NewImageFromImage(u.placeholder)
			img.FillMode = canvas.ImageFillContain
			img.SetMinSize(fyne.NewSize(196, 80))

			titleSeg := &widget.TextSegment{
				Text: "Game Title",
				Style: widget.RichTextStyle{
					SizeName:  theme.SizeNameSubHeadingText,
					TextStyle: fyne.TextStyle{Bold: true},
					Inline:    true,
				},
			}
			titleRT := widget.NewRichText(titleSeg)
			titleRT.Truncation = fyne.TextTruncateEllipsis

			discountBox := newBadgeBox("-50%", 16, steamDiscountBg, steamDiscountFg, 66)
			origPrice := newStrikePrice(13, u.mutedTextColor())

			arrowTxt := canvas.NewText("→", u.mutedTextColor())
			arrowTxt.TextSize = 14

			finalPrice := canvas.NewText("¥0", u.salePriceColor())
			finalPrice.TextSize = 19
			finalPrice.TextStyle = fyne.TextStyle{Bold: true}

			histLowBadge := newBadgeBox("★最安", 11, histLowMatchBg, badgeWhiteFg, 0)
			histLowBadge.root.Hide()
			histLowTxt := canvas.NewText("", u.mutedTextColor())
			histLowTxt.TextSize = 11

			reviewTxt := canvas.NewText("", u.mutedTextColor())
			reviewTxt.TextSize = 12
			reviewTxt.TextStyle = fyne.TextStyle{Bold: true}

			priceRow := container.NewHBox(
				discountBox.root,
				container.NewCenter(origPrice.root),
				container.NewCenter(arrowTxt),
				container.NewCenter(finalPrice),
				container.NewCenter(histLowBadge.root),
				container.NewCenter(histLowTxt),
				layout.NewSpacer(),
				container.NewCenter(reviewTxt),
			)

			originBadge := newBadgeBox("未判定", 11, originUnknownBg, badgeWhiteFg, 64)
			wishlistBadge := newBadgeBox("★WL", 11, wishlistBadgeBg, badgeWhiteFg, 48)
			wishlistBadge.root.Hide()
			ownedBadge := newBadgeBox("所持済", 11, ownedBadgeBg, badgeWhiteFg, 52)
			ownedBadge.root.Hide()

			badges := container.NewHBox(
				container.NewCenter(originBadge.root),
				container.NewCenter(wishlistBadge.root),
				container.NewCenter(ownedBadge.root),
			)

			devLabel := widget.NewLabel("開発: - / 販売: -")
			devLabel.Truncation = fyne.TextTruncateEllipsis

			devRow := container.NewBorder(nil, nil, badges, nil, devLabel)

			reasonLabel := widget.NewLabel("根拠: -")
			reasonLabel.Truncation = fyne.TextTruncateEllipsis
			reasonLabel.Importance = widget.LowImportance

			textCol := container.NewVBox(titleRT, priceRow, devRow, reasonLabel)
			inner := container.NewBorder(nil, nil, img, nil, textCol)

			cBg, cBorder := u.cardColors()
			card := newCardSurface(inner, cBg, cBorder, 6, 10)
			rowRoot := container.New(layout.NewCustomPaddedLayout(3, 3, 4, 6), card.root)
			rowWrapper := newListScrollWrapper(rowRoot, func() *widget.List { return u.gameList }, wheelScrollMultiplier)

			refs := &listRowRefs{
				itemIdx:       -1,
				card:          card,
				thumb:         img,
				titleRT:       titleRT,
				titleSeg:      titleSeg,
				discountBox:   discountBox,
				origPrice:     origPrice,
				arrowTxt:      arrowTxt,
				finalPrice:    finalPrice,
				histLowBadge:  histLowBadge,
				histLowTxt:    histLowTxt,
				reviewTxt:     reviewTxt,
				originBadge:   originBadge,
				wishlistBadge: wishlistBadge,
				ownedBadge:    ownedBadge,
				devLabel:      devLabel,
				reasonLabel:   reasonLabel,
			}
			rowWrapper.onTapped = func() {
				if refs.itemIdx >= 0 && refs.itemIdx < len(u.filteredGames) {
					u.gameList.Select(refs.itemIdx)
				}
			}
			rowWrapper.onSecondaryTapped = func(ev *fyne.PointEvent) {
				u.showGameRowContextMenu(refs.itemIdx, ev)
			}
			u.rowRefs[rowWrapper] = refs
			return rowWrapper
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if id < 0 || id >= len(u.filteredGames) {
				return
			}
			refs, ok := u.rowRefs[obj]
			if !ok {
				return
			}
			refs.itemIdx = id

			cBg, cBorder := u.cardColors()
			refs.card.SetColors(cBg, cBorder)

			cg := u.filteredGames[id]
			g := cg.Game

			refs.thumb.Image = u.getOrLoadImage(g.ThumbnailURL)
			refs.thumb.Refresh()

			refs.titleSeg.Text = g.Name
			refs.titleRT.Refresh()

			muted := u.mutedTextColor()
			if g.DiscountPercent > 0 {
				refs.discountBox.Set(fmt.Sprintf("-%d%%", g.DiscountPercent), steamDiscountBg, steamDiscountFg)
				refs.origPrice.Set(g.FormattedOriginal, muted)
				refs.arrowTxt.Text = "→"
				refs.arrowTxt.Color = muted
				refs.arrowTxt.Refresh()
				refs.finalPrice.Text = g.FormattedFinal
				refs.finalPrice.Color = u.salePriceColor()
				refs.finalPrice.Refresh()
			} else {
				switch {
				case g.IsComingSoon:
					refs.discountBox.Set("近日登場", normalPriceBg, badgeWhiteFg)
					if g.ReleaseDateText != "" {
						refs.finalPrice.Text = g.ReleaseDateText
					} else {
						refs.finalPrice.Text = "未発売"
					}
				case g.IsFree:
					refs.discountBox.Set("無料", normalPriceBg, badgeWhiteFg)
					refs.finalPrice.Text = "無料プレイ"
				case g.FormattedFinal != "":
					refs.discountBox.Set("定価", normalPriceBg, badgeWhiteFg)
					refs.finalPrice.Text = g.FormattedFinal
				default:
					refs.discountBox.Set("未発売/無料", normalPriceBg, badgeWhiteFg)
					refs.finalPrice.Text = "-"
				}
				refs.origPrice.Set("", muted)
				refs.arrowTxt.Text = ""
				refs.arrowTxt.Refresh()
				refs.finalPrice.Color = muted
				refs.finalPrice.Refresh()
			}

			if hist, ok := u.steamCli.CachedPriceHistory(g.AppID); ok && hist != nil && hist.HasData {
				status := hist.CompareCurrent(g.FinalPriceCents, g.DiscountPercent)
				switch status {
				case steam.LowStatusNewRecord:
					refs.histLowBadge.Set("★最安更新", histLowNewBg, badgeWhiteFg)
					refs.histLowBadge.root.Show()
					refs.histLowTxt.Text = fmt.Sprintf("(従来最安 %s/-%d%%)", hist.FormattedLowestPrice(), hist.LowestDiscountPct)
				case steam.LowStatusMatch:
					refs.histLowBadge.Set("★過去最安", histLowMatchBg, badgeWhiteFg)
					refs.histLowBadge.root.Show()
					refs.histLowTxt.Text = ""
				default:
					refs.histLowBadge.root.Hide()
					refs.histLowTxt.Text = fmt.Sprintf("最安 %s (-%d%%)", hist.FormattedLowestPrice(), hist.LowestDiscountPct)
				}
				refs.histLowTxt.Color = muted
				refs.histLowTxt.Refresh()
			} else {
				refs.histLowBadge.root.Hide()
				refs.histLowTxt.Text = ""
				refs.histLowTxt.Refresh()
			}

			if g.ReviewScoreLabel != "" && g.ReviewCount > 0 {
				refs.reviewTxt.Text = fmt.Sprintf("%s %d%% (%s件)", g.ReviewScoreLabel, g.ReviewPercent, formatCommaInt(g.ReviewCount))
				refs.reviewTxt.Color = u.reviewColor(g.ReviewPercent)
			} else {
				refs.reviewTxt.Text = ""
				refs.reviewTxt.Color = muted
			}
			refs.reviewTxt.Refresh()

			obg, ofg := originBadgeColors(cg.Origin.Origin)
			refs.originBadge.Set(cg.Origin.Origin.LabelJP(), obg, ofg)

			if u.isWishlisted(g.AppID) {
				refs.wishlistBadge.root.Show()
			} else {
				refs.wishlistBadge.root.Hide()
			}
			if u.isOwned(g.AppID) {
				refs.ownedBadge.root.Show()
			} else {
				refs.ownedBadge.root.Hide()
			}

			devText := strings.Join(g.Developers, ", ")
			if devText == "" {
				devText = "(開発元不明)"
			}
			pubText := strings.Join(g.Publishers, ", ")
			refs.devLabel.SetText(fmt.Sprintf("開発: %s  /  販売: %s", devText, pubText))

			if cg.Origin.HasJPPublisherNote {
				refs.reasonLabel.Importance = widget.WarningImportance
			} else {
				refs.reasonLabel.Importance = widget.LowImportance
			}
			refs.reasonLabel.SetText("根拠: " + cg.Origin.Reason)
			refs.reasonLabel.Refresh()
		},
	)
	u.gameList.OnSelected = func(id widget.ListItemID) {
		u.selectedIdx = id
		u.updateDetailPanel()
	}

	// Pager bar at the bottom of the left game list
	u.firstPageBtn = widget.NewButton("« 最初", func() {
		go u.fetchCurrentView(0, false)
	})
	u.prevPageBtn = widget.NewButton("‹ 前へ", func() {
		step := u.selectedFetchCount()
		prev := u.currentOffset - step
		if prev < 0 {
			prev = 0
		}
		go u.fetchCurrentView(prev, false)
	})
	u.pageLabel = widget.NewLabel("ページ 1 / 1")
	u.pageLabel.Alignment = fyne.TextAlignCenter

	u.nextPageBtn = widget.NewButton("次へ ›", func() {
		next := u.nextFetchOffset
		if next <= u.currentOffset {
			next = u.currentOffset + u.selectedFetchCount()
		}
		go u.fetchCurrentView(next, false)
	})
	u.loadMoreBtn = widget.NewButton("+さらに追加", func() {
		next := u.nextFetchOffset
		if next <= u.currentOffset {
			next = u.currentOffset + u.selectedFetchCount()
		}
		go u.fetchCurrentView(next, true)
	})

	pagerBar := container.NewVBox(
		widget.NewSeparator(),
		container.NewBorder(
			nil, nil,
			container.NewHBox(u.firstPageBtn, u.prevPageBtn),
			container.NewHBox(u.nextPageBtn, u.loadMoreBtn),
			u.pageLabel,
		),
	)
	leftPane := container.NewBorder(nil, pagerBar, nil, nil, u.gameList)

	// Right Pane: Rich Steam Store Mini-Page Detail Panel
	u.detailPreview = newTappablePreview(u.placeholder, fyne.NewSize(460, 295), func() {
		u.onPreviewTapped()
	})

	u.detailPlayVideoBtn = widget.NewButtonWithIcon("この動画を再生", theme.MediaPlayIcon(), func() {
		if cg, ok := u.currentSelected(); ok && u.detailMediaIdx >= 0 && u.detailMediaIdx < len(u.detailMedia) && u.detailMedia[u.detailMediaIdx].IsVideo {
			u.playTrailer(u.detailMedia[u.detailMediaIdx].Movie, cg.Game.Name, cg.Game.StoreURL)
		}
	})
	u.detailPlayVideoBtn.Importance = widget.HighImportance

	u.detailSaveVideoBtn = widget.NewButtonWithIcon("動画を保存 (.mp4)", theme.DownloadIcon(), func() {
		if cg, ok := u.currentSelected(); ok && u.detailMediaIdx >= 0 && u.detailMediaIdx < len(u.detailMedia) && u.detailMedia[u.detailMediaIdx].IsVideo {
			u.saveTrailer(u.detailMedia[u.detailMediaIdx].Movie, cg.Game.Name)
		}
	})
	u.detailVideoActions = container.NewHBox(u.detailPlayVideoBtn, u.detailSaveVideoBtn)
	u.detailVideoActions.Hide()

	u.detailThumbsBox = container.New(newFlowWrapLayout(6, 6, 480))
	u.detailThumbsBox.Hide()

	u.detailTitleSeg = &widget.TextSegment{
		Text: "左の一覧からゲームを選択してください",
		Style: widget.RichTextStyle{
			SizeName:  theme.SizeNameHeadingText,
			TextStyle: fyne.TextStyle{Bold: true},
		},
	}
	u.detailTitleRT = widget.NewRichText(u.detailTitleSeg)
	u.detailTitleRT.Wrapping = fyne.TextWrapBreak

	u.detailMetaRow = widget.NewLabel("")
	u.detailMetaRow.Importance = widget.LowImportance
	u.detailMetaRow.Wrapping = fyne.TextWrapBreak

	u.detailUserFlags = widget.NewLabel("")
	u.detailUserFlags.TextStyle = fyne.TextStyle{Bold: true}

	u.detailDeckBadge = newBadgeBox("", 11, deckVerifiedBg, badgeWhiteFg, 0)
	u.detailDeckBadge.root.Hide()
	u.detailCtrlBadge = newBadgeBox("", 11, hwBadgeBg, badgeWhiteFg, 0)
	u.detailCtrlBadge.root.Hide()
	u.detailVRBadge = newBadgeBox("", 11, hwBadgeBg, badgeWhiteFg, 0)
	u.detailVRBadge.root.Hide()

	u.detailDiscount = newBadgeBox("-0%", 22, steamDiscountBg, steamDiscountFg, 86)
	u.detailOrigPrice = newStrikePrice(16, u.mutedTextColor())
	u.detailArrow = canvas.NewText("→", u.mutedTextColor())
	u.detailArrow.TextSize = 18
	u.detailFinalPrice = canvas.NewText("", u.salePriceColor())
	u.detailFinalPrice.TextSize = 26
	u.detailFinalPrice.TextStyle = fyne.TextStyle{Bold: true}

	u.detailPriceRow = container.NewHBox(
		u.detailDiscount.root,
		container.NewCenter(u.detailOrigPrice.root),
		container.NewCenter(u.detailArrow),
		container.NewCenter(u.detailFinalPrice),
	)
	u.detailHistLowBadge = newBadgeBox("", 11, histLowMatchBg, badgeWhiteFg, 0)
	u.detailHistLowBadge.root.Hide()
	u.detailHistLowLabel = widget.NewLabel("")
	u.detailHistLowLabel.Wrapping = fyne.TextWrapBreak
	histLowRow := container.NewBorder(nil, nil, container.NewCenter(u.detailHistLowBadge.root), nil, u.detailHistLowLabel)

	u.detailSaleEnd = widget.NewLabel("")
	u.detailSaleEnd.Importance = widget.LowImportance
	u.detailSaleEnd.Wrapping = fyne.TextWrapBreak

	u.openStoreBtn = widget.NewButtonWithIcon("Steam ストア", theme.ComputerIcon(), func() {
		if cg, ok := u.currentSelected(); ok {
			u.openExternalURL(cg.Game.StoreURL)
		}
	})
	u.openStoreBtn.Importance = widget.HighImportance
	u.openStoreBtn.Disable()

	u.openClientBtn = widget.NewButton("Steamクライアント", func() {
		if cg, ok := u.currentSelected(); ok {
			u.openExternalURL(fmt.Sprintf("steam://store/%d", cg.Game.AppID))
		}
	})
	u.openClientBtn.Disable()

	u.openSteamDBBtn = widget.NewButton("SteamDB(最安履歴)", func() {
		if cg, ok := u.currentSelected(); ok {
			u.openExternalURL(fmt.Sprintf("https://steamdb.info/app/%d/", cg.Game.AppID))
		}
	})
	u.openSteamDBBtn.Disable()

	u.copyURLBtn = widget.NewButtonWithIcon("URLコピー", theme.ContentCopyIcon(), func() {
		if cg, ok := u.currentSelected(); ok {
			u.fyneApp.Clipboard().SetContent(cg.Game.StoreURL)
			u.statusLabel.SetText("ストアURLをコピーしました")
		}
	})
	u.copyURLBtn.Disable()

	u.copyTitleBtn = widget.NewButtonWithIcon("ゲーム名をコピー", theme.ContentCopyIcon(), func() {
		if cg, ok := u.currentSelected(); ok {
			u.copyGameTitle(cg.Game)
		}
	})
	u.copyTitleBtn.Disable()

	u.addToListBtn = widget.NewButtonWithIcon("リストに追加", theme.ContentAddIcon(), func() {
		u.promptAddSelectedToList()
	})
	u.addToListBtn.Disable()

	actionRow := container.NewGridWithColumns(2,
		u.openStoreBtn, u.openClientBtn,
		u.openSteamDBBtn, u.copyURLBtn,
		u.copyTitleBtn, u.addToListBtn,
	)

	cBg, cBorder := u.cardColors()
	u.detailPriceCard = newCardSurface(
		container.NewVBox(u.detailPriceRow, histLowRow, u.detailSaleEnd, actionRow),
		cBg, cBorder, 10, 12,
	)
	u.detailPriceCard.root.Hide()

	u.detailReviews = canvas.NewText("", u.mutedTextColor())
	u.detailReviews.TextSize = 14
	u.detailReviews.TextStyle = fyne.TextStyle{Bold: true}

	u.detailOrigin = widget.NewLabel("")
	u.detailOrigin.Wrapping = fyne.TextWrapBreak

	u.detailDev = widget.NewLabel("")
	u.detailDev.Wrapping = fyne.TextWrapBreak

	u.detailPub = widget.NewLabel("")
	u.detailPub.Wrapping = fyne.TextWrapBreak

	u.copyDevBtn = widget.NewButtonWithIcon("デベロッパー名をコピー", theme.ContentCopyIcon(), func() {
		if cg, ok := u.currentSelected(); ok {
			u.copyDevelopers(cg.Game)
		}
	})
	u.copyDevBtn.Disable()

	u.copyPubBtn = widget.NewButtonWithIcon("パブリッシャー名をコピー", theme.ContentCopyIcon(), func() {
		if cg, ok := u.currentSelected(); ok {
			u.copyPublishers(cg.Game)
		}
	})
	u.copyPubBtn.Disable()

	u.markJPBtn = widget.NewButton("日本に登録", func() {
		u.applyManualOverride(jpdev.OriginJP)
	})
	u.markForeignBtn = widget.NewButton("海外に登録", func() {
		u.applyManualOverride(jpdev.OriginForeign)
	})
	u.clearMarkBtn = widget.NewButton("手動解除", func() {
		u.applyManualOverride(jpdev.OriginUnknown)
	})
	u.markJPBtn.Disable()
	u.markForeignBtn.Disable()
	u.clearMarkBtn.Disable()

	u.detailOriginCard = newCardSurface(
		container.NewVBox(
			u.detailOrigin,
			u.detailDev,
			u.detailPub,
			container.NewGridWithColumns(2, u.copyDevBtn, u.copyPubBtn),
			widget.NewLabelWithStyle("デベロッパー判定の手動補正 (ローカル保存):", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewHBox(u.markJPBtn, u.markForeignBtn, u.clearMarkBtn),
		),
		cBg, cBorder, 8, 10,
	)
	u.detailOriginCard.root.Hide()

	u.detailTagChips = container.New(newFlowWrapLayout(6, 6, 480))

	u.detailDescStatus = widget.NewLabel("")
	u.detailDescStatus.Importance = widget.LowImportance
	u.detailDesc = newJPRichDesc(u.isDark)

	metaStatusLine := container.New(newFlowWrapLayout(6, 4, 480),
		container.NewCenter(u.detailDeckBadge.root),
		container.NewCenter(u.detailCtrlBadge.root),
		container.NewCenter(u.detailVRBadge.root),
		u.detailUserFlags,
	)

	detailContent := container.New(layout.NewCustomPaddedLayout(6, 16, 10, 14),
		container.NewVBox(
			u.detailPreview,
			u.detailVideoActions,
			u.detailThumbsBox,
			u.detailTitleRT,
			u.detailMetaRow,
			metaStatusLine,
			u.detailPriceCard.root,
			u.detailReviews,
			u.detailOriginCard.root,
			widget.NewLabelWithStyle("タグ (クリックで検索):", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			u.detailTagChips,
			widget.NewSeparator(),
			widget.NewLabelWithStyle("このゲームについて", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			u.detailDescStatus,
			u.detailDesc,
		),
	)
	detailScroll := newFastVScroll(detailContent, wheelScrollMultiplier)

	split := container.NewHSplit(leftPane, detailScroll)
	split.Offset = 0.54

	root := container.NewBorder(topBox, nil, nil, nil, split)
	u.window.SetContent(root)

	// Attach change callbacks only after all widgets are fully constructed.
	// Row 1 (Search Conditions): changing dropdowns never fires a network call; user clicks Search / Refresh.
	u.viewModeSelect.OnChanged = func(mode string) {
		if (mode == viewModeWishlistOnSale || mode == viewModeWishlistAll) && strings.TrimSpace(u.cfg.SteamID) == "" {
			dialog.ShowInformation("Steam連携が必要です", "ウィッシュリストを表示するには、まず「Steam連携」で SteamID またはプロフィールURL を設定してください。", u.window)
			u.viewModeSelect.SetSelected(viewModeSales)
			u.showAccountSettingsDialog()
			return
		}
		if (mode == viewModeOwnedOnSale || mode == viewModeOwnedAll) && (strings.TrimSpace(u.cfg.SteamID) == "" || strings.TrimSpace(u.cfg.APIKey) == "") {
			dialog.ShowInformation("Steam連携が必要です", "所持ゲーム一覧を表示するには、「Steam連携」で Steam Web API キーと SteamID（またはプロフィールURL）の両方を設定してください。", u.window)
			u.viewModeSelect.SetSelected(viewModeSales)
			u.showAccountSettingsDialog()
			return
		}
		u.syncDiscountSelectEnabled()
		u.markSearchConditionsDirty()
	}
	u.earlyAccessSelect.OnChanged = func(_ string) { u.markSearchConditionsDirty() }
	u.tagSelect.OnChanged = func(_ string) { u.markSearchConditionsDirty() }
	u.controllerSelect.OnChanged = func(_ string) { u.markSearchConditionsDirty() }
	u.vrSelect.OnChanged = func(_ string) { u.markSearchConditionsDirty() }
	u.discountSelect.OnChanged = func(_ string) { u.markSearchConditionsDirty() }
	u.steamSortSelect.OnChanged = func(_ string) { u.markSearchConditionsDirty() }
	u.countSelect.OnChanged = func(_ string) { u.markSearchConditionsDirty() }

	// Row 2 (Instant Local Filters): apply immediately to already-fetched results with zero network calls.
	u.originSelect.OnChanged = func(_ string) { u.applyFiltersAndSort() }
	u.maxPriceSelect.OnChanged = func(_ string) { u.applyFiltersAndSort() }
	u.priceLowSelect.OnChanged = func(_ string) { u.applyFiltersAndSort() }
	u.minReviewSelect.OnChanged = func(_ string) { u.applyFiltersAndSort() }
	u.sortSelect.OnChanged = func(_ string) { u.applyFiltersAndSort() }
	u.hideOwnedCheck.OnChanged = func(checked bool) {
		u.cfg.HideOwned = checked
		_ = config.Save(u.configPath, u.cfg)
		u.applyFiltersAndSort()
	}
	u.wishlistOnlyCheck.OnChanged = func(_ bool) {
		u.applyFiltersAndSort()
	}
	u.syncDiscountSelectEnabled()
	u.updatePagerControls(false)
}

func (u *AppUI) toggleTheme() {
	nextDark := !u.isDark()
	u.themeObj.SetDark(nextDark)
	if nextDark {
		u.cfg.Theme = "dark"
	} else {
		u.cfg.Theme = "light"
	}
	_ = config.Save(u.configPath, u.cfg)
	u.fyneApp.Settings().SetTheme(u.themeObj)

	cBg, cBorder := u.cardColors()
	u.detailPriceCard.SetColors(cBg, cBorder)
	u.detailOriginCard.SetColors(cBg, cBorder)
	u.updateThemeButtonLabel()
	u.gameList.Refresh()
	u.detailDesc.Refresh()
	u.updateDetailPanel()
}

func (u *AppUI) updateThemeButtonLabel() {
	if u.themeToggleBtn == nil {
		return
	}
	if u.isDark() {
		u.themeToggleBtn.SetText("☀ ライト")
	} else {
		u.themeToggleBtn.SetText("🌙 ダーク")
	}
}

func (u *AppUI) updateAccountButtonLabel() {
	if u.accountBtn == nil {
		return
	}
	if u.cfg.PersonaName != "" {
		u.accountBtn.SetText(u.cfg.PersonaName)
	} else if u.cfg.SteamID != "" {
		u.accountBtn.SetText("連携済")
	} else {
		u.accountBtn.SetText("Steam連携")
	}
}

func (u *AppUI) openExternalURL(rawURL string) {
	if parsed, err := url.Parse(rawURL); err == nil {
		_ = u.fyneApp.OpenURL(parsed)
	}
}

func (u *AppUI) initialLoad() {
	u.setBusy(true, "Steamタグ一覧を取得中...")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	tags, err := u.steamCli.FetchPopularTags(ctx)
	cancel()

	if err == nil && len(tags) > 0 {
		options := make([]string, 0, 121)
		options = append(options, "(すべてのタグ)")
		tagNameMap := make(map[int]string, len(tags))
		tagByName := make(map[string]int, len(tags))
		tagIDMap := make(map[string]int, 120)

		limit := len(tags)
		if limit > 120 {
			limit = 120
		}
		for _, t := range tags {
			tagNameMap[t.TagID] = t.Name
			normTag := strings.ToLower(strings.TrimSpace(t.Name))
			if normTag != "" {
				if _, exists := tagByName[normTag]; !exists {
					tagByName[normTag] = t.TagID
				}
			}
		}
		for i := 0; i < limit; i++ {
			t := tags[i]
			label := t.Name
			if _, exists := tagIDMap[label]; exists {
				label = fmt.Sprintf("%s (%d)", t.Name, t.TagID)
			}
			options = append(options, label)
			tagIDMap[label] = t.TagID
		}

		fyne.Do(func() {
			u.tags = tags
			u.tagNameByID = tagNameMap
			u.tagIDByName = tagByName
			u.tagIDByOption = tagIDMap
			u.tagSelect.Options = options
			u.tagSelect.Refresh()
		})
	}

	if strings.TrimSpace(u.cfg.SteamID) != "" {
		u.syncUserLibrarySilently()
	}

	u.initialLoaded = true
	u.fetchCurrentView(0, false)
}

func (u *AppUI) syncUserLibrarySilently() (ownedCnt, wlCnt int, warnMsg string) {
	steamID := strings.TrimSpace(u.cfg.SteamID)
	apiKey := strings.TrimSpace(u.cfg.APIKey)
	if steamID == "" {
		return 0, 0, ""
	}

	u.setBusy(true, "所持ゲーム・ウィッシュリストを同期中...")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	var owned map[int]bool
	var wl []steam.WishlistEntry
	var errs []string

	if apiKey != "" {
		if m, err := u.steamCli.FetchOwnedGames(ctx, apiKey, steamID); err == nil {
			owned = m
		} else {
			errs = append(errs, "所持ゲーム取得エラー: "+err.Error())
		}
	}
	if items, err := u.steamCli.FetchWishlist(ctx, apiKey, steamID); err == nil {
		wl = items
	} else {
		errs = append(errs, "ウィッシュリスト取得エラー: "+err.Error())
	}

	wlSet := make(map[int]bool, len(wl))
	for _, it := range wl {
		if it.AppID > 0 {
			wlSet[it.AppID] = true
		}
	}

	u.userMu.Lock()
	if owned != nil {
		u.ownedSet = owned
	}
	u.wishlistEntries = wl
	u.wishlistSet = wlSet
	u.userMu.Unlock()

	fyne.Do(func() {
		u.updateStatsLabel()
	})

	return len(owned), len(wl), strings.Join(errs, " / ")
}

// resolveSearchTags checks whether all whitespace-separated tokens in raw match known Steam Japanese tag names.
func (u *AppUI) resolveSearchTags(raw string) ([]int, []string, bool) {
	tokens := splitSearchTokens(raw)
	if len(tokens) == 0 || len(u.tagIDByName) == 0 {
		return nil, nil, false
	}
	ids := make([]int, 0, len(tokens))
	names := make([]string, 0, len(tokens))
	seen := make(map[int]bool, len(tokens))
	for _, tok := range tokens {
		tid, ok := u.tagIDByName[strings.ToLower(tok)]
		if !ok || tid <= 0 {
			return nil, nil, false
		}
		if !seen[tid] {
			seen[tid] = true
			ids = append(ids, tid)
			if name, ok := u.tagNameByID[tid]; ok {
				names = append(names, name)
			} else {
				names = append(names, tok)
			}
		}
	}
	return ids, names, len(ids) > 0
}

func splitSearchTokens(raw string) []string {
	replaced := strings.ReplaceAll(raw, "\u3000", " ")
	return strings.Fields(replaced)
}

func (u *AppUI) triggerSearch() {
	u.activeSearch = strings.TrimSpace(u.searchEntry.Text)
	if u.isWishlistMode() && !u.searchConditionsDirty && len(u.allGames) > 0 {
		u.applyFiltersAndSort()
		if u.activeSearch != "" {
			u.statusLabel.SetText(fmt.Sprintf("ウィッシュリスト内を検索: 「%s」", u.activeSearch))
		} else {
			u.statusLabel.SetText("検索条件をクリアしました")
		}
		return
	}
	u.clearSearchConditionsDirty()
	go u.fetchCurrentView(0, false)
}

func (u *AppUI) clearSearch() {
	u.searchEntry.SetText("")
	if u.activeSearch == "" && !u.searchConditionsDirty {
		return
	}
	u.activeSearch = ""
	if u.isWishlistMode() && !u.searchConditionsDirty && len(u.allGames) > 0 {
		u.applyFiltersAndSort()
		u.statusLabel.SetText("検索条件をクリアしました")
		return
	}
	u.clearSearchConditionsDirty()
	go u.fetchCurrentView(0, false)
}

func (u *AppUI) fetchCurrentView(startOffset int, appendMode bool) {
	var mode string
	done := make(chan struct{})
	fyne.Do(func() {
		mode = u.viewModeSelect.Selected
		u.clearSearchConditionsDirty()
		close(done)
	})
	<-done

	switch mode {
	case viewModeWishlistOnSale:
		u.fetchWishlistView(false)
	case viewModeWishlistAll:
		u.fetchWishlistView(true)
	case viewModeOwnedOnSale:
		u.fetchOwnedView(startOffset, appendMode, false)
	case viewModeOwnedAll:
		u.fetchOwnedView(startOffset, appendMode, true)
	default:
		u.fetchSales(startOffset, appendMode)
	}
}

func (u *AppUI) fetchWishlistView(includeNonDiscounted bool) {
	u.setBusy(true, "ウィッシュリストのセール情報を取得中...")
	defer u.setBusy(false, "")

	steamID := strings.TrimSpace(u.cfg.SteamID)
	apiKey := strings.TrimSpace(u.cfg.APIKey)
	if steamID == "" {
		fyne.Do(func() {
			u.statusLabel.SetText("SteamID が未設定です")
		})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Second)
	defer cancel()

	entries, err := u.steamCli.FetchWishlist(ctx, apiKey, steamID)
	if err != nil {
		fyne.Do(func() {
			u.statusLabel.SetText("ウィッシュリスト取得エラー: " + err.Error())
			dialog.ShowError(err, u.window)
		})
		return
	}
	if apiKey != "" {
		if owned, err := u.steamCli.FetchOwnedGames(ctx, apiKey, steamID); err == nil {
			u.userMu.Lock()
			u.ownedSet = owned
			u.userMu.Unlock()
		}
	}

	wlSet := make(map[int]bool, len(entries))
	appIDs := make([]int, 0, len(entries))
	for _, e := range entries {
		if e.AppID > 0 {
			wlSet[e.AppID] = true
			appIDs = append(appIDs, e.AppID)
		}
	}
	u.userMu.Lock()
	u.wishlistEntries = entries
	u.wishlistSet = wlSet
	u.userMu.Unlock()

	if len(appIDs) == 0 {
		fyne.Do(func() {
			u.allGames = nil
			u.totalMatching = 0
			u.currentOffset = 0
			u.nextFetchOffset = 0
			u.selectedIdx = -1
			u.applyFiltersAndSort()
			u.updatePagerControls(false)
			u.statusLabel.SetText("ウィッシュリストが空、または非公開設定です")
		})
		return
	}

	exclusion := u.contentExclusionFromConfig()
	u.setBusy(true, fmt.Sprintf("ウィッシュリスト %d件の詳細・価格を一括取得中...", len(appIDs)))
	items, err := u.steamCli.FetchStoreItemsWithExclusion(ctx, appIDs, apiKey, includeNonDiscounted, exclusion)
	if err != nil {
		fyne.Do(func() {
			u.statusLabel.SetText("詳細取得エラー: " + err.Error())
			dialog.ShowError(err, u.window)
		})
		return
	}

	classified := make([]classifiedGame, 0, len(items))
	for _, g := range items {
		res := u.classifier.Classify(g.AppID, g.Developers, g.Publishers)
		classified = append(classified, classifiedGame{
			Game:   g,
			Origin: res,
		})
	}

	fyne.Do(func() {
		u.allGames = classified
		u.totalMatching = len(entries)
		u.currentOffset = 0
		u.nextFetchOffset = len(entries)
		u.selectedIdx = -1
		u.applyFiltersAndSort()
		u.gameList.ScrollToTop()
		u.updatePagerControls(false)
		u.statusLabel.SetText(fmt.Sprintf("ウィッシュリスト更新完了 (%s)", time.Now().Format("15:04:05")))
	})
	go u.fetchPriceHistoryAsync(extractAppIDs(classified))
}

func (u *AppUI) fetchOwnedView(startOffset int, appendMode bool, includeNonDiscounted bool) {
	if startOffset < 0 {
		startOffset = 0
	}
	modeLabel := "所持ゲーム（セール）"
	if includeNonDiscounted {
		modeLabel = "所持ゲーム（全件）"
	}
	u.setBusy(true, modeLabel+"を取得中...")
	defer u.setBusy(false, "")

	var (
		steamID       string
		apiKey        string
		fetchCount    int
		minDisc       int
		steamSort     int
		selectedTagID int
		eaFilter      steam.EarlyAccessFilter
		ctrlFilter    steam.ControllerFilter
		vrFilter      steam.VRFilter
		searchTokens  []string
		exclusion     steam.ContentExclusion
	)

	done := make(chan struct{})
	fyne.Do(func() {
		steamID = strings.TrimSpace(u.cfg.SteamID)
		apiKey = strings.TrimSpace(u.cfg.APIKey)
		fetchCount = u.selectedFetchCount()
		minDisc = u.selectedMinDiscount()
		steamSort = u.selectedSteamSort()
		if u.tagSelect != nil {
			selectedTagID = u.tagIDByOption[u.tagSelect.Selected]
		}
		eaFilter = u.selectedEarlyAccessFilter()
		ctrlFilter = u.selectedControllerFilter()
		vrFilter = u.selectedVRFilter()
		searchTokens = splitSearchTokens(strings.ToLower(strings.TrimSpace(u.activeSearch)))
		exclusion = u.contentExclusionFromConfig()
		close(done)
	})
	<-done

	if steamID == "" || apiKey == "" {
		fyne.Do(func() {
			u.statusLabel.SetText("所持ゲーム一覧の取得には Steam Web API キーと SteamID の両方が必要です")
		})
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	// Refresh owned game list on page 1 / fresh fetch.
	if startOffset == 0 && !appendMode {
		entries, err := u.steamCli.FetchOwnedGamesDetailed(ctx, apiKey, steamID)
		if err != nil {
			fyne.Do(func() {
				u.statusLabel.SetText("所持ゲーム取得エラー: " + err.Error())
				dialog.ShowError(err, u.window)
			})
			return
		}

		ownedMap := make(map[int]bool, len(entries))
		for _, e := range entries {
			if e.AppID > 0 {
				ownedMap[e.AppID] = true
			}
		}

		if steamSort == steam.SortAlphabetical {
			sort.SliceStable(entries, func(i, j int) bool {
				ni := strings.ToLower(entries[i].Name)
				nj := strings.ToLower(entries[j].Name)
				if ni != nj {
					return ni < nj
				}
				return entries[i].AppID < entries[j].AppID
			})
		}

		u.userMu.Lock()
		u.ownedSet = ownedMap
		u.ownedEntriesCache = entries
		u.ownedOnSaleCache = nil
		u.ownedScanCursor = 0
		u.userMu.Unlock()

		if len(entries) == 0 {
			fyne.Do(func() {
				u.allGames = nil
				u.totalMatching = 0
				u.currentOffset = 0
				u.nextFetchOffset = 0
				u.selectedIdx = -1
				u.applyFiltersAndSort()
				u.updatePagerControls(false)
				u.statusLabel.SetText("所持ゲームが0件、または取得できませんでした")
			})
			return
		}
	}

	needTotal := startOffset + fetchCount
	const scanBatch = 50

	for {
		u.userMu.RLock()
		curFound := len(u.ownedOnSaleCache)
		curCursor := u.ownedScanCursor
		totalOwned := len(u.ownedEntriesCache)
		var chunkIDs []int
		if curFound < needTotal && curCursor < totalOwned {
			end := curCursor + scanBatch
			if end > totalOwned {
				end = totalOwned
			}
			chunkIDs = make([]int, 0, end-curCursor)
			for _, e := range u.ownedEntriesCache[curCursor:end] {
				if e.AppID > 0 {
					chunkIDs = append(chunkIDs, e.AppID)
				}
			}
		}
		u.userMu.RUnlock()

		if len(chunkIDs) == 0 {
			break
		}

		u.setBusy(true, fmt.Sprintf("%sを確認中... (%d/%d本確認 / %d件ヒット)", modeLabel, curCursor+len(chunkIDs), totalOwned, curFound))

		items, err := u.steamCli.FetchStoreItemsWithExclusion(ctx, chunkIDs, apiKey, includeNonDiscounted, exclusion)
		if err != nil {
			fyne.Do(func() {
				u.statusLabel.SetText("所持ゲーム詳細取得エラー: " + err.Error())
				dialog.ShowError(err, u.window)
			})
			return
		}

		byID := make(map[int]steam.GameItem, len(items))
		for _, it := range items {
			byID[it.AppID] = it
		}

		var batchMatched []classifiedGame
		for _, id := range chunkIDs {
			it, ok := byID[id]
			if !ok {
				continue
			}
			if !includeNonDiscounted && it.DiscountPercent < minDisc {
				continue
			}
			if !it.MatchesEarlyAccess(eaFilter) {
				continue
			}
			if selectedTagID > 0 && !containsInt(it.TagIDs, selectedTagID) {
				continue
			}
			if !it.MatchesHardware(ctrlFilter, vrFilter) {
				continue
			}
			if len(searchTokens) > 0 && !u.matchesSearchTokens(it, searchTokens) {
				continue
			}
			res := u.classifier.Classify(it.AppID, it.Developers, it.Publishers)
			batchMatched = append(batchMatched, classifiedGame{
				Game:   it,
				Origin: res,
			})
		}

		u.userMu.Lock()
		u.ownedScanCursor += len(chunkIDs)
		u.ownedOnSaleCache = append(u.ownedOnSaleCache, batchMatched...)
		u.userMu.Unlock()
	}

	u.userMu.RLock()
	totalFound := len(u.ownedOnSaleCache)
	scanned := u.ownedScanCursor
	totalOwned := len(u.ownedEntriesCache)
	sliceStart := startOffset
	if sliceStart > totalFound {
		sliceStart = totalFound
	}
	sliceEnd := needTotal
	if sliceEnd > totalFound {
		sliceEnd = totalFound
	}
	pageItems := make([]classifiedGame, sliceEnd-sliceStart)
	copy(pageItems, u.ownedOnSaleCache[sliceStart:sliceEnd])
	u.userMu.RUnlock()

	fyne.Do(func() {
		if appendMode {
			existing := make(map[int]bool, len(u.allGames))
			for _, cg := range u.allGames {
				existing[cg.Game.AppID] = true
			}
			for _, cg := range pageItems {
				if !existing[cg.Game.AppID] {
					existing[cg.Game.AppID] = true
					u.allGames = append(u.allGames, cg)
				}
			}
			u.nextFetchOffset = sliceEnd
		} else {
			u.allGames = pageItems
			u.currentOffset = sliceStart
			u.nextFetchOffset = sliceEnd
			u.selectedIdx = -1
		}
		u.totalMatching = totalFound
		u.applyFiltersAndSort()
		if !appendMode {
			u.gameList.ScrollToTop()
		}
		u.updatePagerControls(false)
		if scanned < totalOwned {
			u.statusLabel.SetText(fmt.Sprintf("%s更新完了 (%d/%d本確認 / %s)", modeLabel, scanned, totalOwned, time.Now().Format("15:04:05")))
		} else {
			u.statusLabel.SetText(fmt.Sprintf("%s更新完了 (全%d本中 %d件該当 / %s)", modeLabel, totalOwned, totalFound, time.Now().Format("15:04:05")))
		}
	})
	go u.fetchPriceHistoryAsync(extractAppIDs(pageItems))
}

func (u *AppUI) matchesSearchTokens(g steam.GameItem, searchTokens []string) bool {
	if len(searchTokens) == 0 {
		return true
	}
	var tagNames []string
	for _, tid := range g.TagIDs {
		if name, ok := u.tagNameByID[tid]; ok {
			tagNames = append(tagNames, name)
		}
	}
	haystack := strings.ToLower(
		g.Name + " " +
			strings.Join(g.Developers, " ") + " " +
			strings.Join(g.Publishers, " ") + " " +
			strings.Join(tagNames, " "),
	)
	for _, tok := range searchTokens {
		if !strings.Contains(haystack, tok) {
			return false
		}
	}
	return true
}

func (u *AppUI) fetchSales(startOffset int, appendMode bool) {
	if startOffset < 0 {
		startOffset = 0
	}

	var opts steam.QueryOptions
	var fetchCount int
	var matchedTagNames []string
	var modeName string

	done := make(chan struct{})
	fyne.Do(func() {
		modeName = u.viewModeSelect.Selected
		opts = steam.QueryOptions{
			Start:              startOffset,
			Sort:               u.selectedSteamSort(),
			Scope:              u.selectedCatalogScope(),
			MinDiscountPercent: u.selectedMinDiscount(),
			EarlyAccess:        u.selectedEarlyAccessFilter(),
			Controller:         u.selectedControllerFilter(),
			VR:                 u.selectedVRFilter(),
			Exclusion:          u.contentExclusionFromConfig(),
			APIKey:             u.cfg.APIKey,
		}
		tagSet := make(map[int]bool)
		if tid, ok := u.tagIDByOption[u.tagSelect.Selected]; ok && tid > 0 {
			opts.TagIDs = append(opts.TagIDs, tid)
			tagSet[tid] = true
		}
		if u.activeSearch != "" {
			if searchTagIDs, names, isTagSearch := u.resolveSearchTags(u.activeSearch); isTagSearch {
				matchedTagNames = names
				for _, tid := range searchTagIDs {
					if !tagSet[tid] {
						tagSet[tid] = true
						opts.TagIDs = append(opts.TagIDs, tid)
					}
				}
			} else {
				opts.SearchTerm = u.activeSearch
			}
		}
		fetchCount = u.selectedFetchCount()
		close(done)
	})
	<-done

	u.setBusy(true, fmt.Sprintf("%sを取得中 (開始位置: %d)...", modeName, startOffset+1))
	defer u.setBusy(false, "")

	if len(matchedTagNames) > 0 {
		u.setBusy(true, fmt.Sprintf("タグ検索中: 「%s」 (開始位置: %d)...", strings.Join(matchedTagNames, " + "), startOffset+1))
	} else if opts.SearchTerm != "" {
		u.setBusy(true, fmt.Sprintf("キーワード検索中: 「%s」 (開始位置: %d)...", opts.SearchTerm, startOffset+1))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	pageSize := 100
	if opts.SearchTerm != "" {
		pageSize = 50
	}
	collected := make([]steam.GameItem, 0, fetchCount)
	seen := make(map[int]bool, fetchCount)
	totalMatching := 0
	endOffset := startOffset

	for fetchedRaw := 0; fetchedRaw < fetchCount; {
		need := fetchCount - fetchedRaw
		if need > pageSize {
			need = pageSize
		}
		opts.Start = startOffset + fetchedRaw
		opts.Count = need

		res, err := u.steamCli.QueryDiscountedGames(ctx, opts)
		if err != nil {
			fyne.Do(func() {
				u.statusLabel.SetText("取得エラー: " + err.Error())
				dialog.ShowError(err, u.window)
			})
			return
		}
		totalMatching = res.TotalMatching
		fetchedRaw += need
		endOffset = startOffset + fetchedRaw

		for _, it := range res.Items {
			if !seen[it.AppID] {
				seen[it.AppID] = true
				collected = append(collected, it)
			}
		}
		if len(res.Items) == 0 || endOffset >= totalMatching {
			if endOffset > totalMatching {
				endOffset = totalMatching
			}
			break
		}
	}

	classified := make([]classifiedGame, 0, len(collected))
	for _, g := range collected {
		res := u.classifier.Classify(g.AppID, g.Developers, g.Publishers)
		classified = append(classified, classifiedGame{
			Game:   g,
			Origin: res,
		})
	}

	fyne.Do(func() {
		if appendMode {
			existing := make(map[int]bool, len(u.allGames))
			for _, cg := range u.allGames {
				existing[cg.Game.AppID] = true
			}
			for _, cg := range classified {
				if !existing[cg.Game.AppID] {
					existing[cg.Game.AppID] = true
					u.allGames = append(u.allGames, cg)
				}
			}
			u.nextFetchOffset = endOffset
		} else {
			u.allGames = classified
			u.currentOffset = startOffset
			u.nextFetchOffset = endOffset
			u.selectedIdx = -1
		}
		u.totalMatching = totalMatching
		u.applyFiltersAndSort()
		if !appendMode {
			u.gameList.ScrollToTop()
		}
		u.updatePagerControls(false)
		if len(matchedTagNames) > 0 {
			u.statusLabel.SetText(fmt.Sprintf("タグ検索「%s」完了 (%s)", strings.Join(matchedTagNames, " + "), time.Now().Format("15:04:05")))
		} else if opts.SearchTerm != "" {
			u.statusLabel.SetText(fmt.Sprintf("キーワード検索「%s」完了 (%s)", opts.SearchTerm, time.Now().Format("15:04:05")))
		} else {
			u.statusLabel.SetText(fmt.Sprintf("更新完了 (%s)", time.Now().Format("15:04:05")))
		}
	})
	go u.fetchPriceHistoryAsync(extractAppIDs(classified))
}

func (u *AppUI) syncWikidata() {
	u.setBusy(true, "Wikidata SPARQL から日本/海外デベロッパー辞書を取得中...")
	defer u.setBusy(false, "")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	wd, err := jpdev.SyncWikidata(ctx)
	if err != nil {
		fyne.Do(func() {
			u.statusLabel.SetText("Wikidata同期エラー: " + err.Error())
			dialog.ShowError(err, u.window)
		})
		return
	}
	if err := u.classifier.SetWikidata(wd); err != nil {
		fyne.Do(func() {
			dialog.ShowError(err, u.window)
		})
		return
	}

	fyne.Do(func() {
		u.reclassifyAll()
		u.statusLabel.SetText(fmt.Sprintf("Wikidata同期完了 (日本App:%d / 日本開発:%d / 海外開発:%d)",
			len(wd.JPAppIDs), len(wd.JPDevNames), len(wd.ForeignDevNames)))
	})
}

func (u *AppUI) reclassifyAll() {
	for i := range u.allGames {
		g := u.allGames[i].Game
		u.allGames[i].Origin = u.classifier.Classify(g.AppID, g.Developers, g.Publishers)
	}
	u.applyFiltersAndSort()
	u.updateDetailPanel()
}

func (u *AppUI) selectedMaxPriceYen() int64 {
	if u.maxPriceSelect == nil {
		return 0
	}
	switch u.maxPriceSelect.Selected {
	case "¥500以下":
		return 500
	case "¥1,000以下":
		return 1000
	case "¥2,000以下":
		return 2000
	case "¥3,000以下":
		return 3000
	case "¥5,000以下":
		return 5000
	default:
		return 0
	}
}

func (u *AppUI) selectedMinReviewPct() int {
	if u.minReviewSelect == nil {
		return 0
	}
	switch u.minReviewSelect.Selected {
	case "好評以上(70%+)":
		return 70
	case "非常に好評(80%+)":
		return 80
	case "圧倒的(95%+)":
		return 95
	default:
		return 0
	}
}

func (u *AppUI) applyFiltersAndSort() {
	if u.originSelect == nil || u.searchEntry == nil || u.sortSelect == nil || u.gameList == nil {
		return
	}
	originFilter := u.originSelect.Selected
	searchTokens := splitSearchTokens(strings.ToLower(strings.TrimSpace(u.activeSearch)))
	sortMode := u.sortSelect.Selected
	hideOwned := u.hideOwnedCheck != nil && u.hideOwnedCheck.Checked
	wlOnly := u.wishlistOnlyCheck != nil && u.wishlistOnlyCheck.Checked
	wlMode := u.isWishlistMode()
	ownedMode := u.isOwnedMode()
	minDisc := u.selectedMinDiscount()
	maxPriceYen := u.selectedMaxPriceYen()
	priceLowFilter := "すべて"
	if u.priceLowSelect != nil && u.priceLowSelect.Selected != "" {
		priceLowFilter = u.priceLowSelect.Selected
	}
	minReviewPct := u.selectedMinReviewPct()
	eaFilter := u.selectedEarlyAccessFilter()
	ctrlFilter := u.selectedControllerFilter()
	vrFilter := u.selectedVRFilter()

	selectedTagID := 0
	if u.tagSelect != nil {
		selectedTagID = u.tagIDByOption[u.tagSelect.Selected]
	}

	out := make([]classifiedGame, 0, len(u.allGames))
	for _, cg := range u.allGames {
		switch originFilter {
		case "日本開発のみ":
			if cg.Origin.Origin != jpdev.OriginJP {
				continue
			}
		case "海外開発のみ":
			if cg.Origin.Origin != jpdev.OriginForeign {
				continue
			}
		case "未判定のみ":
			if cg.Origin.Origin != jpdev.OriginUnknown {
				continue
			}
		case "日本＋未判定":
			if cg.Origin.Origin == jpdev.OriginForeign {
				continue
			}
		}

		if hideOwned && !ownedMode && u.isOwned(cg.Game.AppID) {
			continue
		}
		if wlOnly && !u.isWishlisted(cg.Game.AppID) {
			continue
		}

		if maxPriceYen > 0 {
			// Steam stores JPY in cents (1 yen = 100 cents). Exclude unpriced items when filtering by budget.
			if cg.Game.FinalPriceCents <= 0 || cg.Game.FinalPriceCents > maxPriceYen*100 {
				continue
			}
		}

		if priceLowFilter != "すべて" {
			hist, ok := u.steamCli.CachedPriceHistory(cg.Game.AppID)
			var lowStatus steam.HistoricalLowStatus
			if ok && hist != nil && hist.HasData {
				lowStatus = hist.CompareCurrent(cg.Game.FinalPriceCents, cg.Game.DiscountPercent)
			}
			switch priceLowFilter {
			case "最安値のみ":
				if lowStatus != steam.LowStatusMatch {
					continue
				}
			case "最安値更新のみ":
				if lowStatus != steam.LowStatusNewRecord {
					continue
				}
			case "最安値＋更新":
				if lowStatus != steam.LowStatusMatch && lowStatus != steam.LowStatusNewRecord {
					continue
				}
			}
		}

		if minReviewPct > 0 {
			if cg.Game.ReviewCount == 0 || cg.Game.ReviewPercent < minReviewPct {
				continue
			}
		}

		if wlMode {
			if u.viewModeSelect.Selected == viewModeWishlistOnSale && cg.Game.DiscountPercent < minDisc {
				continue
			}
			if !cg.Game.MatchesEarlyAccess(eaFilter) {
				continue
			}
			if selectedTagID > 0 && !containsInt(cg.Game.TagIDs, selectedTagID) {
				continue
			}
			if !cg.Game.MatchesHardware(ctrlFilter, vrFilter) {
				continue
			}
		}

		if wlMode && len(searchTokens) > 0 {
			var tagNames []string
			for _, tid := range cg.Game.TagIDs {
				if name, ok := u.tagNameByID[tid]; ok {
					tagNames = append(tagNames, name)
				}
			}
			haystack := strings.ToLower(
				cg.Game.Name + " " +
					strings.Join(cg.Game.Developers, " ") + " " +
					strings.Join(cg.Game.Publishers, " ") + " " +
					strings.Join(tagNames, " "),
			)
			matchedAll := true
			for _, tok := range searchTokens {
				if !strings.Contains(haystack, tok) {
					matchedAll = false
					break
				}
			}
			if !matchedAll {
				continue
			}
		}
		out = append(out, cg)
	}

	switch sortMode {
	case "名前順 (A→Z)":
		sort.SliceStable(out, func(i, j int) bool {
			ni := strings.ToLower(out[i].Game.Name)
			nj := strings.ToLower(out[j].Game.Name)
			if ni != nj {
				return ni < nj
			}
			return out[i].Game.AppID < out[j].Game.AppID
		})
	case "ウィッシュリスト優先":
		sort.SliceStable(out, func(i, j int) bool {
			wi := u.isWishlisted(out[i].Game.AppID)
			wj := u.isWishlisted(out[j].Game.AppID)
			if wi != wj {
				return wi
			}
			return out[i].Game.DiscountPercent > out[j].Game.DiscountPercent
		})
	case "値引き率が高い順":
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Game.DiscountPercent != out[j].Game.DiscountPercent {
				return out[i].Game.DiscountPercent > out[j].Game.DiscountPercent
			}
			return out[i].Game.FinalPriceCents < out[j].Game.FinalPriceCents
		})
	case "価格が安い順":
		sort.SliceStable(out, func(i, j int) bool {
			pi, pj := out[i].Game.FinalPriceCents, out[j].Game.FinalPriceCents
			if pi == 0 && pj != 0 {
				return false
			}
			if pj == 0 && pi != 0 {
				return true
			}
			return pi < pj
		})
	case "レビュー評価順":
		sort.SliceStable(out, func(i, j int) bool {
			if out[i].Game.ReviewPercent != out[j].Game.ReviewPercent {
				return out[i].Game.ReviewPercent > out[j].Game.ReviewPercent
			}
			return out[i].Game.ReviewCount > out[j].Game.ReviewCount
		})
	default:
		if wlMode {
			sort.SliceStable(out, func(i, j int) bool {
				if out[i].Game.DiscountPercent != out[j].Game.DiscountPercent {
					return out[i].Game.DiscountPercent > out[j].Game.DiscountPercent
				}
				return out[i].Game.Name < out[j].Game.Name
			})
		}
	}

	u.filteredGames = out
	u.gameList.UnselectAll()
	u.gameList.Refresh()
	u.updateStatsLabel()
}

func (u *AppUI) updateStatsLabel() {
	jpCnt, foreignCnt, unknownCnt := 0, 0, 0
	for _, cg := range u.allGames {
		switch cg.Origin.Origin {
		case jpdev.OriginJP:
			jpCnt++
		case jpdev.OriginForeign:
			foreignCnt++
		default:
			unknownCnt++
		}
	}

	u.userMu.RLock()
	ownedCnt := len(u.ownedSet)
	wlCnt := len(u.wishlistSet)
	u.userMu.RUnlock()

	userStr := "Steam未連携"
	if u.cfg.SteamID != "" {
		userStr = fmt.Sprintf("所持:%d / ★WL:%d", ownedCnt, wlCnt)
	}

	wdJPApps, _, _, wdLoaded := u.classifier.WikidataStats()
	wdStr := "WD:未同期"
	if wdLoaded {
		wdStr = fmt.Sprintf("WD:済(%d)", wdJPApps)
	}

	totalLabel := fmt.Sprintf("全%s件", formatCommaInt(u.totalMatching))
	if u.isWishlistMode() {
		totalLabel = fmt.Sprintf("WL総数%d件", u.totalMatching)
	}

	u.statsLabel.SetText(fmt.Sprintf(
		"表示 %d / 取得 %d件 (%s)  |  日本:%d 海外:%d 未判定:%d  |  %s  |  %s",
		len(u.filteredGames), len(u.allGames), totalLabel,
		jpCnt, foreignCnt, unknownCnt, userStr, wdStr,
	))
}

func (u *AppUI) currentSelected() (classifiedGame, bool) {
	if u.selectedIdx < 0 || u.selectedIdx >= len(u.filteredGames) {
		return classifiedGame{}, false
	}
	return u.filteredGames[u.selectedIdx], true
}

func (u *AppUI) selectDetailMedia(idx int) {
	if idx < 0 || idx >= len(u.detailMedia) {
		return
	}
	u.detailMediaIdx = idx
	m := u.detailMedia[idx]
	u.detailPreview.SetImage(u.getOrLoadImage(m.ThumbURL))
	u.detailPreview.SetMode(true, m.IsVideo, m.Movie.Name)
	u.updateDetailVideoActionsVisibility(m.IsVideo)
	for i, th := range u.detailThumbs {
		th.SetActive(i == idx)
	}
}

func (u *AppUI) updateDetailVideoActionsVisibility(isVideo bool) {
	if u.detailVideoActions == nil {
		return
	}
	if isVideo {
		u.detailVideoActions.Show()
	} else {
		u.detailVideoActions.Hide()
	}
}

func (u *AppUI) setDetailMediaItems(items []detailMediaItem) {
	u.detailMedia = items
	u.detailMediaIdx = 0
	u.detailThumbs = nil

	if len(items) == 0 {
		u.detailPreview.SetImage(u.placeholder)
		u.detailPreview.SetMode(false, false, "")
		u.updateDetailVideoActionsVisibility(false)
		u.detailThumbsBox.Objects = nil
		u.detailThumbsBox.Hide()
		return
	}

	u.detailPreview.SetImage(u.getOrLoadImage(items[0].ThumbURL))
	u.detailPreview.SetMode(true, items[0].IsVideo, items[0].Movie.Name)
	u.updateDetailVideoActionsVisibility(items[0].IsVideo)

	if len(items) > 1 {
		objs := make([]fyne.CanvasObject, 0, len(items))
		for i, m := range items {
			idx := i
			th := newTappableThumb(u.getOrLoadImage(m.ThumbURL), fyne.NewSize(96, 54), m.IsVideo, func() {
				u.selectDetailMedia(idx)
			})
			th.SetActive(i == 0)
			u.detailThumbs = append(u.detailThumbs, th)
			objs = append(objs, th)
		}
		u.detailThumbsBox.Objects = objs
		u.detailThumbsBox.Show()
		u.detailThumbsBox.Refresh()
	} else {
		u.detailThumbsBox.Objects = nil
		u.detailThumbsBox.Hide()
	}
}

func (u *AppUI) onPreviewTapped() {
	if u.detailMediaIdx < 0 || u.detailMediaIdx >= len(u.detailMedia) {
		return
	}
	cg, ok := u.currentSelected()
	if !ok {
		return
	}
	m := u.detailMedia[u.detailMediaIdx]
	if m.IsVideo {
		u.playTrailer(m.Movie, cg.Game.Name, cg.Game.StoreURL)
		return
	}
	u.openMediaLightbox(u.detailMediaIdx, cg.Game)
}

func (u *AppUI) playTrailer(movie steam.MovieItem, gameName, storeURL string) {
	usedAppWin, playerURL, err := steam.OpenTrailerWindow(movie, gameName, storeURL)
	if err != nil {
		dialog.ShowError(err, u.window)
		return
	}
	if !usedAppWin {
		u.openExternalURL(playerURL)
		u.statusLabel.SetText("トレーラーをブラウザで再生中: " + movie.Name)
		return
	}
	u.statusLabel.SetText("トレーラーを専用ウィンドウで再生中: " + movie.Name)
}

func (u *AppUI) saveTrailer(movie steam.MovieItem, gameName string) {
	if u.savingVideo {
		u.statusLabel.SetText("別の動画を保存中です。完了までお待ちください。")
		return
	}
	u.savingVideo = true
	if u.detailSaveVideoBtn != nil {
		u.detailSaveVideoBtn.SetText("保存中...")
		u.detailSaveVideoBtn.Disable()
	}
	u.statusLabel.SetText("動画の保存先を選択してください...")

	resetState := func() {
		u.savingVideo = false
		if u.detailSaveVideoBtn != nil {
			u.detailSaveVideoBtn.SetText("動画を保存 (.mp4)")
			u.detailSaveVideoBtn.Enable()
		}
	}

	defName := steam.SanitizeTrailerFilename(gameName, movie.Name)
	showNativeSaveMP4Dialog(u.window, defName, func(destPath string) {
		u.runTrailerDownload(movie, destPath, resetState)
	}, func() {
		resetState()
		u.statusLabel.SetText("動画の保存をキャンセルしました")
	})
}

func (u *AppUI) runTrailerDownload(movie steam.MovieItem, destPath string, resetState func()) {
	u.statusLabel.SetText("動画を保存中: " + filepath.Base(destPath) + " ...")
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		method, err := steam.DownloadTrailer(ctx, movie, destPath)
		fyne.Do(func() {
			if err != nil {
				if errors.Is(err, steam.ErrFFmpegRequired) && steam.CanAutoInstallFFmpeg() {
					resetState()
					u.promptInstallFFmpegAndRetry(movie, destPath)
					return
				}
				resetState()
				u.statusLabel.SetText("動画保存エラー: " + err.Error())
				dialog.ShowError(err, u.window)
				return
			}
			resetState()
			u.statusLabel.SetText(fmt.Sprintf("動画を保存しました (%s): %s", method, filepath.Base(destPath)))
		})
	}()
}

func (u *AppUI) promptInstallFFmpegAndRetry(movie steam.MovieItem, destPath string) {
	msg := widget.NewLabel(
		"この動画は内蔵リマクサ非対応の HLS 形式のため、保存に ffmpeg が必要です。\n\n" +
			"winget を使って ffmpeg (Gyan.FFmpeg) を自動インストールし、そのまま保存を再試行しますか？",
	)
	msg.Wrapping = fyne.TextWrapWord

	d := dialog.NewCustomConfirm("ffmpeg の自動インストール", "ffmpeg をインストール (winget)", "キャンセル", msg, func(ok bool) {
		if !ok {
			u.statusLabel.SetText("動画の保存をキャンセルしました")
			return
		}
		u.savingVideo = true
		if u.detailSaveVideoBtn != nil {
			u.detailSaveVideoBtn.SetText("ffmpeg導入中...")
			u.detailSaveVideoBtn.Disable()
		}
		u.statusLabel.SetText("ffmpeg を winget でインストール中... (数十秒かかります)")
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			err := steam.InstallFFmpeg(ctx)
			fyne.Do(func() {
				resetState := func() {
					u.savingVideo = false
					if u.detailSaveVideoBtn != nil {
						u.detailSaveVideoBtn.SetText("動画を保存 (.mp4)")
						u.detailSaveVideoBtn.Enable()
					}
				}
				if err != nil {
					resetState()
					u.statusLabel.SetText("ffmpeg インストールエラー: " + err.Error())
					dialog.ShowError(err, u.window)
					return
				}
				if u.detailSaveVideoBtn != nil {
					u.detailSaveVideoBtn.SetText("保存中...")
				}
				u.runTrailerDownload(movie, destPath, resetState)
			})
		}()
	}, u.window)
	d.Resize(fyne.NewSize(460, 210))
	d.Show()
}

func (u *AppUI) openMediaLightbox(startIdx int, g steam.GameItem) {
	if len(u.detailMedia) == 0 {
		return
	}
	curIdx := startIdx

	img := canvas.NewImageFromImage(u.placeholder)
	img.FillMode = canvas.ImageFillContain

	winSz := u.window.Canvas().Size()
	dlgW := winSz.Width * 0.90
	dlgH := winSz.Height * 0.88
	if dlgW < 760 {
		dlgW = 760
	}
	if dlgH < 520 {
		dlgH = 520
	}
	img.SetMinSize(fyne.NewSize(dlgW-60, dlgH-140))

	captionLbl := widget.NewLabel("")
	captionLbl.Alignment = fyne.TextAlignCenter
	captionLbl.TextStyle = fyne.TextStyle{Bold: true}

	playBtn := widget.NewButtonWithIcon("この動画を再生", theme.MediaPlayIcon(), func() {
		if curIdx >= 0 && curIdx < len(u.detailMedia) && u.detailMedia[curIdx].IsVideo {
			u.playTrailer(u.detailMedia[curIdx].Movie, g.Name, g.StoreURL)
		}
	})
	playBtn.Importance = widget.HighImportance
	playBtn.Hide()

	saveBtn := widget.NewButtonWithIcon("動画を保存 (.mp4)", theme.DownloadIcon(), func() {
		if curIdx >= 0 && curIdx < len(u.detailMedia) && u.detailMedia[curIdx].IsVideo {
			u.saveTrailer(u.detailMedia[curIdx].Movie, g.Name)
		}
	})
	saveBtn.Hide()

	var updateLightbox func()
	prevBtn := widget.NewButton("‹ 前へ", func() {
		if curIdx > 0 {
			curIdx--
			updateLightbox()
		}
	})
	nextBtn := widget.NewButton("次へ ›", func() {
		if curIdx < len(u.detailMedia)-1 {
			curIdx++
			updateLightbox()
		}
	})

	updateLightbox = func() {
		m := u.detailMedia[curIdx]
		targetURL := m.FullURL
		if targetURL == "" {
			targetURL = m.ThumbURL
		}
		u.lightboxImg = img
		u.lightboxURL = targetURL

		// Show cached image immediately, or show thumbnail while full-res loads transiently (without polluting thumbnail cache).
		if fullIm, hasFull := u.imgCache.Get(targetURL); hasFull {
			img.Image = fullIm
		} else {
			img.Image = u.getOrLoadImage(m.ThumbURL)
			if targetURL != m.ThumbURL {
				go u.loadLightboxImage(targetURL)
			}
		}
		img.Refresh()

		if m.IsVideo {
			captionLbl.SetText(fmt.Sprintf("動画 (%d / %d): %s", curIdx+1, len(u.detailMedia), m.Movie.Name))
			playBtn.Show()
			saveBtn.Show()
		} else {
			captionLbl.SetText(fmt.Sprintf("画像 (%d / %d) — %s", curIdx+1, len(u.detailMedia), g.Name))
			playBtn.Hide()
			saveBtn.Hide()
		}

		if curIdx > 0 {
			prevBtn.Enable()
		} else {
			prevBtn.Disable()
		}
		if curIdx < len(u.detailMedia)-1 {
			nextBtn.Enable()
		} else {
			nextBtn.Disable()
		}
	}

	updateLightbox()

	navBar := container.NewBorder(
		nil, nil,
		prevBtn,
		container.NewHBox(playBtn, saveBtn, nextBtn),
		captionLbl,
	)
	content := container.NewBorder(nil, navBar, nil, nil, img)

	d := dialog.NewCustom(g.Name, "閉じる", content, u.window)
	d.SetOnClosed(func() {
		img.Image = nil
		u.lightboxImg = nil
		u.lightboxURL = ""
	})
	d.Resize(fyne.NewSize(dlgW, dlgH))
	d.Show()
}

func (u *AppUI) loadFullAppDetails(appID int, headerURL string, fallbackShots []string, fallbackShort string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	details, err := u.steamCli.FetchAppDetails(ctx, appID)
	fyne.Do(func() {
		// Ignore stale responses if the user already selected another game.
		if u.detailAppIDShown != appID {
			return
		}
		if err != nil || details == nil {
			u.detailDescStatus.SetText("")
			if fallbackShort != "" {
				u.detailDesc.SetPlainText(fallbackShort)
			}
			return
		}

		u.detailDescStatus.SetText("")
		if len(details.AboutBlocks) > 0 {
			u.detailDesc.SetBlocks(details.AboutBlocks)
		} else if fallbackShort != "" {
			u.detailDesc.SetPlainText(fallbackShort)
		}

		// Rebuild media strip with header + up to 3 trailers + up to 10 high-res screenshots.
		media := make([]detailMediaItem, 0, 14)
		if headerURL != "" {
			media = append(media, detailMediaItem{
				ThumbURL: headerURL,
				FullURL:  headerURL,
			})
		}
		maxMovies := len(details.Movies)
		if maxMovies > 3 {
			maxMovies = 3
		}
		for i := 0; i < maxMovies; i++ {
			mv := details.Movies[i]
			thumb := mv.ThumbnailURL
			if thumb == "" {
				thumb = headerURL
			}
			media = append(media, detailMediaItem{
				ThumbURL: thumb,
				FullURL:  thumb,
				IsVideo:  true,
				Movie:    mv,
			})
		}
		maxShots := len(details.Screenshots)
		if maxShots > 10 {
			maxShots = 10
		}
		for i := 0; i < maxShots; i++ {
			ss := details.Screenshots[i]
			media = append(media, detailMediaItem{
				ThumbURL: ss.ThumbURL,
				FullURL:  ss.FullURL,
			})
		}
		if len(media) == 0 {
			for _, s := range fallbackShots {
				media = append(media, detailMediaItem{ThumbURL: s, FullURL: s})
			}
		}
		u.setDetailMediaItems(media)
	})
}

func (u *AppUI) updateDetailPanel() {
	cg, ok := u.currentSelected()
	if !ok {
		u.detailAppIDShown = 0
		u.detailTitleSeg.Text = "左の一覧からゲームを選択してください"
		u.detailTitleRT.Refresh()
		u.detailMetaRow.SetText("")
		u.detailUserFlags.SetText("")
		u.detailDeckBadge.root.Hide()
		u.detailCtrlBadge.root.Hide()
		u.detailVRBadge.root.Hide()
		u.detailHistLowBadge.root.Hide()
		u.detailHistLowLabel.SetText("")
		u.setDetailMediaItems(nil)
		u.detailPriceCard.root.Hide()
		u.detailOriginCard.root.Hide()
		u.detailReviews.Text = ""
		u.detailReviews.Refresh()
		u.detailTagChips.Objects = nil
		u.detailTagChips.Refresh()
		u.detailDescStatus.SetText("")
		u.detailDesc.SetBlocks(nil)
		u.openStoreBtn.Disable()
		u.openClientBtn.Disable()
		u.openSteamDBBtn.Disable()
		u.copyURLBtn.Disable()
		u.copyTitleBtn.Disable()
		u.copyDevBtn.Disable()
		u.copyPubBtn.Disable()
		u.addToListBtn.Disable()
		u.markJPBtn.Disable()
		u.markForeignBtn.Disable()
		u.clearMarkBtn.Disable()
		return
	}

	g := cg.Game
	u.detailAppIDShown = g.AppID

	// Immediately populate preview & thumbnails from already-loaded query data.
	initMedia := make([]detailMediaItem, 0, 1+len(g.Screenshots))
	if g.HeaderURL != "" {
		initMedia = append(initMedia, detailMediaItem{ThumbURL: g.HeaderURL, FullURL: g.HeaderURL})
	}
	for _, sURL := range g.Screenshots {
		full := strings.Replace(sURL, ".600x338.jpg", ".1920x1080.jpg", 1)
		initMedia = append(initMedia, detailMediaItem{ThumbURL: sURL, FullURL: full})
	}
	u.setDetailMediaItems(initMedia)

	u.detailTitleSeg.Text = g.Name
	u.detailTitleRT.Refresh()

	// Metadata line: AppID + Release Date + OS support
	var metaParts []string
	metaParts = append(metaParts, fmt.Sprintf("AppID: %d", g.AppID))
	if g.ReleaseDateUnix > 0 {
		metaParts = append(metaParts, "発売: "+time.Unix(g.ReleaseDateUnix, 0).Local().Format("2006-01-02"))
	} else if g.IsComingSoon {
		if g.ReleaseDateText != "" {
			metaParts = append(metaParts, "近日登場: "+g.ReleaseDateText)
		} else {
			metaParts = append(metaParts, "近日登場 (未発売)")
		}
	}
	if g.IsEarlyAccessGame() {
		metaParts = append(metaParts, "早期アクセス")
	}
	var osList []string
	if g.WinSupport {
		osList = append(osList, "Win")
	}
	if g.MacSupport {
		osList = append(osList, "Mac")
	}
	if g.LinuxSupport {
		osList = append(osList, "Linux")
	}
	if len(osList) > 0 {
		metaParts = append(metaParts, "対応OS: "+strings.Join(osList, "/"))
	}
	u.detailMetaRow.SetText(strings.Join(metaParts, "   |   "))

	// Steam Deck, Controller, and VR capability badges
	switch g.SteamDeckCompat {
	case 3:
		u.detailDeckBadge.Set("Deck 確認済み", deckVerifiedBg, badgeWhiteFg)
		u.detailDeckBadge.root.Show()
	case 2:
		u.detailDeckBadge.Set("Deck プレイ可能", deckPlayableBg, badgeWhiteFg)
		u.detailDeckBadge.root.Show()
	default:
		u.detailDeckBadge.root.Hide()
	}

	if g.ControllerFull {
		u.detailCtrlBadge.Set("フルコントローラー", hwBadgeBg, badgeWhiteFg)
		u.detailCtrlBadge.root.Show()
	} else if g.ControllerSupported {
		u.detailCtrlBadge.Set("一部コントローラー", hwBadgeBg, badgeWhiteFg)
		u.detailCtrlBadge.root.Show()
	} else {
		u.detailCtrlBadge.root.Hide()
	}

	if g.VROnly {
		u.detailVRBadge.Set("VR専用", hwBadgeBg, badgeWhiteFg)
		u.detailVRBadge.root.Show()
	} else if g.VRSupported {
		u.detailVRBadge.Set("VR対応", hwBadgeBg, badgeWhiteFg)
		u.detailVRBadge.root.Show()
	} else {
		u.detailVRBadge.root.Hide()
	}

	var flags []string
	if u.isWishlisted(g.AppID) {
		flags = append(flags, "★ ウィッシュリスト")
	}
	if u.isOwned(g.AppID) {
		flags = append(flags, "✔ 所持済み")
	}
	u.detailUserFlags.SetText(strings.Join(flags, "   "))

	// Price card
	muted := u.mutedTextColor()
	if g.DiscountPercent > 0 {
		u.detailDiscount.Set(fmt.Sprintf("-%d%%", g.DiscountPercent), steamDiscountBg, steamDiscountFg)
		u.detailOrigPrice.Set(g.FormattedOriginal, muted)
		u.detailArrow.Text = "→"
		u.detailArrow.Color = muted
		u.detailArrow.Refresh()
		u.detailFinalPrice.Text = g.FormattedFinal
		u.detailFinalPrice.Color = u.salePriceColor()
		u.detailFinalPrice.Refresh()
	} else {
		switch {
		case g.IsComingSoon:
			u.detailDiscount.Set("近日登場", normalPriceBg, badgeWhiteFg)
			if g.ReleaseDateText != "" {
				u.detailFinalPrice.Text = g.ReleaseDateText
			} else {
				u.detailFinalPrice.Text = "未発売"
			}
		case g.IsFree:
			u.detailDiscount.Set("無料", normalPriceBg, badgeWhiteFg)
			u.detailFinalPrice.Text = "無料プレイ"
		case g.FormattedFinal != "":
			u.detailDiscount.Set("定価", normalPriceBg, badgeWhiteFg)
			u.detailFinalPrice.Text = g.FormattedFinal
		default:
			u.detailDiscount.Set("未発売/無料", normalPriceBg, badgeWhiteFg)
			u.detailFinalPrice.Text = "-"
		}
		u.detailOrigPrice.Set("", muted)
		u.detailArrow.Text = ""
		u.detailArrow.Refresh()
		u.detailFinalPrice.Color = muted
		u.detailFinalPrice.Refresh()
	}

	if g.DiscountEndUnix > 0 {
		endTime := time.Unix(g.DiscountEndUnix, 0).Local()
		rem := time.Until(endTime)
		if rem > 0 {
			days := int(rem.Hours()) / 24
			hours := int(rem.Hours()) % 24
			if days > 0 {
				u.detailSaleEnd.SetText(fmt.Sprintf("セール終了まで: あと %d日 %d時間 (%s まで)", days, hours, endTime.Format("01/02 15:04")))
			} else {
				mins := int(rem.Minutes()) % 60
				u.detailSaleEnd.SetText(fmt.Sprintf("セール終了まで: あと %d時間 %d分 (%s まで)", hours, mins, endTime.Format("01/02 15:04")))
			}
		} else {
			u.detailSaleEnd.SetText(fmt.Sprintf("セール終了予定: %s", endTime.Format("2006-01-02 15:04")))
		}
	} else {
		u.detailSaleEnd.SetText("")
	}
	u.updateDetailHistoricalLow(g)
	if _, cached := u.steamCli.CachedPriceHistory(g.AppID); !cached {
		go u.fetchPriceHistoryAsync([]int{g.AppID})
	}
	u.detailPriceCard.root.Show()

	// Color-coded reviews
	if g.ReviewCount > 0 {
		u.detailReviews.Text = fmt.Sprintf("レビュー: %s  (%d%% 好評 / %s件)",
			g.ReviewScoreLabel, g.ReviewPercent, formatCommaInt(g.ReviewCount))
		u.detailReviews.Color = u.reviewColor(g.ReviewPercent)
	} else {
		u.detailReviews.Text = "レビュー: データなし"
		u.detailReviews.Color = muted
	}
	u.detailReviews.Refresh()

	// Classification card
	originHeader := fmt.Sprintf("判定結果: 【%s】", cg.Origin.Origin.LabelJP())
	if cg.Origin.Source != "" {
		originHeader += fmt.Sprintf("  (出典: %s)", cg.Origin.Source)
	}
	originText := originHeader + "\n根拠: " + cg.Origin.Reason
	if len(cg.Origin.Trace) > 0 {
		originText += "\n判定ログ:"
		for _, line := range cg.Origin.Trace {
			originText += "\n  ・" + line
		}
	}
	u.detailOrigin.SetText(originText)
	u.detailDev.SetText("開発元 (Developers): " + joinOrDash(g.Developers))
	u.detailPub.SetText("販売元 (Publishers): " + joinOrDash(g.Publishers))
	u.detailOriginCard.root.Show()

	// Clickable tag chips (clicking a tag searches Steam by that tag!)
	chipObjs := make([]fyne.CanvasObject, 0, len(g.TagIDs))
	maxChips := len(g.TagIDs)
	if maxChips > 12 {
		maxChips = 12
	}
	for i := 0; i < maxChips; i++ {
		tid := g.TagIDs[i]
		tName, exists := u.tagNameByID[tid]
		if !exists {
			tName = strconv.Itoa(tid)
		}
		tagLabel := tName
		btn := widget.NewButton(tagLabel, func() {
			u.searchEntry.SetText(tagLabel)
			u.triggerSearch()
		})
		chipObjs = append(chipObjs, btn)
	}
	u.detailTagChips.Objects = chipObjs
	u.detailTagChips.Refresh()

	u.detailDesc.SetPlainText(g.ShortDescription)
	u.detailDescStatus.SetText("Steam ページ全文・動画を取得中...")
	go u.loadFullAppDetails(g.AppID, g.HeaderURL, g.Screenshots, g.ShortDescription)

	u.openStoreBtn.Enable()
	u.openClientBtn.Enable()
	u.openSteamDBBtn.Enable()
	u.copyURLBtn.Enable()
	u.copyTitleBtn.Enable()
	u.addToListBtn.Enable()
	if len(g.Developers) > 0 {
		u.copyDevBtn.Enable()
		u.markJPBtn.Enable()
		u.markForeignBtn.Enable()
		u.clearMarkBtn.Enable()
	} else {
		u.copyDevBtn.Disable()
		u.markJPBtn.Disable()
		u.markForeignBtn.Disable()
		u.clearMarkBtn.Disable()
	}
	if len(g.Publishers) > 0 {
		u.copyPubBtn.Enable()
	} else {
		u.copyPubBtn.Disable()
	}
}

func (u *AppUI) applyManualOverride(origin jpdev.Origin) {
	cg, ok := u.currentSelected()
	if !ok || len(cg.Game.Developers) == 0 {
		return
	}
	primaryDev := cg.Game.Developers[0]
	if err := u.classifier.SetOverride(primaryDev, origin); err != nil {
		dialog.ShowError(err, u.window)
		return
	}
	u.reclassifyAll()
	u.statusLabel.SetText(fmt.Sprintf("「%s」を %s に登録しました", primaryDev, origin.LabelJP()))
}

func (u *AppUI) applyExclusionConfig(next config.NSFWExclusionConfig) {
	next.Configured = true
	u.cfgMu.Lock()
	u.cfg.NSFWExclusion = next
	cfgCopy := *u.cfg
	u.cfgMu.Unlock()

	_ = config.Save(u.configPath, &cfgCopy)
	u.markSearchConditionsDirty()
	u.updateExcludeButtonLabel()
	if u.statusLabel != nil {
		ex := u.contentExclusionFromConfig()
		if n := ex.ActiveRuleCount(); n > 0 {
			u.statusLabel.SetText(fmt.Sprintf("除外設定を保存しました (ON:%d項目 / 次回の検索・更新から反映)", n))
		} else {
			u.statusLabel.SetText("除外設定を保存しました (OFF / 次回の検索・更新から反映)")
		}
	}
}

func (u *AppUI) showExclusionSettingsDialog() {
	u.cfgMu.Lock()
	cur := u.cfg.NSFWExclusion
	u.cfgMu.Unlock()

	note := widget.NewLabel("チェックを入れた項目を次回の検索・取得から除外します。\n（現在表示中の検索結果には影響しません）")
	note.Wrapping = fyne.TextWrapWord

	enabledCheck := widget.NewCheck("除外を有効にする（デフォルトON）", nil)
	adultOnlyCheck := widget.NewCheck("成人向け性描写 (Adult Only / Steam公式 ID:3)", nil)
	freqNudityCheck := widget.NewCheck("頻繁なヌード・性的表現 (Steam公式 ID:4)", nil)
	someNudityCheck := widget.NewCheck("一部のヌード・性的表現 (Steam公式 ID:1)", nil)
	violenceCheck := widget.NewCheck("頻繁な暴力・ゴア表現 (Steam公式 ID:2)", nil)
	generalMatureCheck := widget.NewCheck("一般的な成人向け表現 (Steam公式 ID:5)", nil)
	hentaiTagCheck := widget.NewCheck("Hentai / NSFW タグ (タグID: 9130, 24904)", nil)
	sexualTagCheck := widget.NewCheck("性的コンテンツ / ヌードタグ (タグID: 12095, 6650)", nil)

	itemChecks := []*widget.Check{
		adultOnlyCheck,
		freqNudityCheck,
		someNudityCheck,
		violenceCheck,
		generalMatureCheck,
		hentaiTagCheck,
		sexualTagCheck,
	}

	syncEnabledState := func(on bool) {
		for _, chk := range itemChecks {
			if on {
				chk.Enable()
			} else {
				chk.Disable()
			}
		}
	}

	loadToChecks := func(c config.NSFWExclusionConfig) {
		enabledCheck.SetChecked(c.Enabled)
		adultOnlyCheck.SetChecked(c.ExcludeAdultOnly)
		freqNudityCheck.SetChecked(c.ExcludeFrequentNudity)
		someNudityCheck.SetChecked(c.ExcludeSomeNudity)
		violenceCheck.SetChecked(c.ExcludeViolenceGore)
		generalMatureCheck.SetChecked(c.ExcludeGeneralMature)
		hentaiTagCheck.SetChecked(c.ExcludeHentaiNSFWTag)
		sexualTagCheck.SetChecked(c.ExcludeSexualNudityTag)
		syncEnabledState(c.Enabled)
	}

	loadToChecks(cur)
	enabledCheck.OnChanged = func(checked bool) {
		syncEnabledState(checked)
	}

	resetBtn := widget.NewButton("デフォルトに戻す", func() {
		loadToChecks(config.DefaultNSFWExclusion())
	})
	selectAllBtn := widget.NewButton("すべて選択", func() {
		loadToChecks(config.NSFWExclusionConfig{
			Configured:             true,
			Enabled:                true,
			ExcludeAdultOnly:       true,
			ExcludeFrequentNudity:  true,
			ExcludeSomeNudity:      true,
			ExcludeViolenceGore:    true,
			ExcludeGeneralMature:   true,
			ExcludeHentaiNSFWTag:   true,
			ExcludeSexualNudityTag: true,
		})
	})
	clearAllBtn := widget.NewButton("すべて解除", func() {
		loadToChecks(config.NSFWExclusionConfig{
			Configured: true,
			Enabled:    false,
		})
	})

	descHeader := widget.NewLabel("■ Steam 公式コンテンツディスクリプタ")
	descHeader.TextStyle = fyne.TextStyle{Bold: true}
	tagHeader := widget.NewLabel("■ Steam ユーザータグ")
	tagHeader.TextStyle = fyne.TextStyle{Bold: true}

	content := container.NewVBox(
		note,
		widget.NewSeparator(),
		enabledCheck,
		widget.NewSeparator(),
		descHeader,
		adultOnlyCheck,
		freqNudityCheck,
		someNudityCheck,
		violenceCheck,
		generalMatureCheck,
		widget.NewSeparator(),
		tagHeader,
		hentaiTagCheck,
		sexualTagCheck,
		widget.NewSeparator(),
		container.NewHBox(resetBtn, selectAllBtn, clearAllBtn),
	)

	d := dialog.NewCustomConfirm("NSFW・成人向け除外設定", "保存", "キャンセル", content, func(ok bool) {
		if !ok {
			return
		}
		u.applyExclusionConfig(config.NSFWExclusionConfig{
			Configured:             true,
			Enabled:                enabledCheck.Checked,
			ExcludeAdultOnly:       adultOnlyCheck.Checked,
			ExcludeFrequentNudity:  freqNudityCheck.Checked,
			ExcludeSomeNudity:      someNudityCheck.Checked,
			ExcludeViolenceGore:    violenceCheck.Checked,
			ExcludeGeneralMature:   generalMatureCheck.Checked,
			ExcludeHentaiNSFWTag:   hentaiTagCheck.Checked,
			ExcludeSexualNudityTag: sexualTagCheck.Checked,
		})
	}, u.window)
	d.Resize(fyne.NewSize(460, 480))
	d.Show()
}

func (u *AppUI) showAccountSettingsDialog() {
	apiEntry := newASCIIEntry(u.window)
	apiEntry.Password = true
	apiEntry.SetPlaceHolder("Steam Web API キー (32桁の英数字)")
	apiEntry.SetText(u.cfg.APIKey)

	steamEntry := newASCIIEntry(u.window)
	steamEntry.SetPlaceHolder("SteamID64 (17桁) または https://steamcommunity.com/id/...")
	if u.cfg.SteamInput != "" {
		steamEntry.SetText(u.cfg.SteamInput)
	} else {
		steamEntry.SetText(u.cfg.SteamID)
	}

	hint := widget.NewLabel("※ 設定は data/config.json に自動保存されます。\n※ 所持ゲーム・ウィッシュリストを取得するには、Steamのプライバシー設定で「ゲームの詳細」を「公開」にしておく必要があります。")
	hint.Wrapping = fyne.TextWrapBreak

	items := []*widget.FormItem{
		widget.NewFormItem("Steam Web API Key", apiEntry),
		widget.NewFormItem("SteamID / URL", steamEntry),
		widget.NewFormItem("", hint),
	}

	d := dialog.NewForm("Steam 連携設定 (APIキー・所持ゲーム・ウィッシュリスト)", "保存して接続テスト", "キャンセル", items, func(confirmed bool) {
		if !confirmed {
			return
		}
		rawKey := strings.TrimSpace(apiEntry.Text)
		rawSteam := strings.TrimSpace(steamEntry.Text)
		go u.saveAndVerifyAccount(rawKey, rawSteam)
	}, u.window)
	d.Resize(fyne.NewSize(560, 290))
	d.Show()
}

func (u *AppUI) saveAndVerifyAccount(rawKey, rawSteam string) {
	u.setBusy(true, "Steam APIキー・プロフィールを検証中...")
	defer u.setBusy(false, "")

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if rawKey == "" && rawSteam == "" {
		u.cfg.APIKey = ""
		u.cfg.SteamID = ""
		u.cfg.SteamInput = ""
		u.cfg.PersonaName = ""
		_ = config.Save(u.configPath, u.cfg)

		u.userMu.Lock()
		u.ownedSet = make(map[int]bool)
		u.wishlistSet = make(map[int]bool)
		u.wishlistEntries = nil
		u.ownedEntriesCache = nil
		u.ownedOnSaleCache = nil
		u.ownedScanCursor = 0
		u.userMu.Unlock()

		fyne.Do(func() {
			u.updateAccountButtonLabel()
			u.applyFiltersAndSort()
			u.updateDetailPanel()
			u.statusLabel.SetText("Steam連携設定をクリアしました")
		})
		return
	}

	var resolvedID string
	var personaName string
	var isPublic = true

	if rawSteam != "" {
		id, err := u.steamCli.ResolveSteamID(ctx, rawKey, rawSteam)
		if err != nil {
			fyne.Do(func() {
				u.statusLabel.SetText("SteamID解決エラー")
				dialog.ShowError(err, u.window)
			})
			return
		}
		resolvedID = id
	}

	if rawKey != "" && resolvedID != "" {
		prof, err := u.steamCli.VerifyUser(ctx, rawKey, resolvedID)
		if err != nil {
			fyne.Do(func() {
				u.statusLabel.SetText("APIキー検証エラー")
				dialog.ShowError(err, u.window)
			})
			return
		}
		personaName = prof.PersonaName
		isPublic = prof.CommunityVisibilityState == 3
	}

	u.cfg.APIKey = rawKey
	u.cfg.SteamID = resolvedID
	u.cfg.SteamInput = rawSteam
	u.cfg.PersonaName = personaName

	if err := config.Save(u.configPath, u.cfg); err != nil {
		fyne.Do(func() {
			dialog.ShowError(fmt.Errorf("設定ファイル保存エラー: %w", err), u.window)
		})
		return
	}

	ownedCnt, wlCnt, warnMsg := u.syncUserLibrarySilently()

	fyne.Do(func() {
		u.updateAccountButtonLabel()
		u.applyFiltersAndSort()
		u.updateDetailPanel()

		summary := "設定を data/config.json に保存しました。\n"
		if personaName != "" {
			summary += fmt.Sprintf("認証OK: %s (SteamID: %s)\n", personaName, resolvedID)
		} else if resolvedID != "" {
			summary += fmt.Sprintf("SteamID: %s\n", resolvedID)
		}
		if resolvedID != "" {
			summary += fmt.Sprintf("所持ゲーム: %d件 / ウィッシュリスト: %d件\n", ownedCnt, wlCnt)
			if !isPublic || (ownedCnt == 0 && wlCnt == 0) {
				summary += "\n※ 所持ゲームやウィッシュリストが0件の場合、Steamのプライバシー設定で「ゲームの詳細」が公開になっているかご確認ください。"
			}
		} else {
			summary += "APIキーのみ保存しました（所持ゲーム・ウィッシュリスト連携には SteamID またはプロフィールURL も入力してください）。"
		}
		if warnMsg != "" {
			summary += "\n警告: " + warnMsg
		}

		u.statusLabel.SetText("Steam連携設定を保存・同期しました")
		dialog.ShowInformation("Steam 連携結果", summary, u.window)
	})
}

func (u *AppUI) setBusy(busy bool, msg string) {
	fyne.Do(func() {
		if busy {
			u.progressBar.Show()
			u.progressBar.Start()
			u.fetchBtn.Disable()
			u.wikidataBtn.Disable()
			u.searchBtn.Disable()
			u.clearSearchBtn.Disable()
		} else {
			u.progressBar.Stop()
			u.progressBar.Hide()
			u.fetchBtn.Enable()
			u.wikidataBtn.Enable()
			u.searchBtn.Enable()
			u.clearSearchBtn.Enable()
		}
		u.updatePagerControls(busy)
		if msg != "" {
			u.statusLabel.SetText(msg)
		}
	})
}

func (u *AppUI) updatePagerControls(busy bool) {
	if u.pageLabel == nil || u.firstPageBtn == nil {
		return
	}
	if u.isWishlistMode() {
		u.pageLabel.SetText(fmt.Sprintf("ウィッシュリスト全件一括表示 (%d件)", len(u.allGames)))
		u.firstPageBtn.Disable()
		u.prevPageBtn.Disable()
		u.nextPageBtn.Disable()
		u.loadMoreBtn.Disable()
		return
	}

	step := u.selectedFetchCount()
	if step <= 0 {
		step = 100
	}

	if u.isOwnedMode() {
		u.userMu.RLock()
		scanned := u.ownedScanCursor
		totalOwned := len(u.ownedEntriesCache)
		totalFound := len(u.ownedOnSaleCache)
		u.userMu.RUnlock()

		curPage := (u.currentOffset / step) + 1
		rangeStart := u.currentOffset + 1
		rangeEnd := u.nextFetchOffset
		hasMore := u.nextFetchOffset < totalFound || scanned < totalOwned

		if rangeEnd == 0 {
			if totalOwned > 0 {
				u.pageLabel.SetText(fmt.Sprintf("ページ 1 (該当なし / 所持%d本確認済)", scanned))
			} else {
				u.pageLabel.SetText("ページ 1 / 1")
			}
		} else if scanned < totalOwned {
			u.pageLabel.SetText(fmt.Sprintf("ページ %d (%d〜%d件 / 所持%d本中%d本確認済)", curPage, rangeStart, rangeEnd, totalOwned, scanned))
		} else {
			totalPages := (totalFound + step - 1) / step
			if totalPages < 1 {
				totalPages = 1
			}
			u.pageLabel.SetText(fmt.Sprintf("ページ %d / %d (%d〜%d件 / 全%s件)", curPage, totalPages, rangeStart, rangeEnd, formatCommaInt(totalFound)))
		}

		if busy {
			u.firstPageBtn.Disable()
			u.prevPageBtn.Disable()
			u.nextPageBtn.Disable()
			u.loadMoreBtn.Disable()
			return
		}
		if u.currentOffset > 0 {
			u.firstPageBtn.Enable()
			u.prevPageBtn.Enable()
		} else {
			u.firstPageBtn.Disable()
			u.prevPageBtn.Disable()
		}
		if hasMore {
			u.nextPageBtn.Enable()
			u.loadMoreBtn.Enable()
		} else {
			u.nextPageBtn.Disable()
			u.loadMoreBtn.Disable()
		}
		return
	}
	totalPages := 1
	if u.totalMatching > 0 {
		totalPages = (u.totalMatching + step - 1) / step
	}
	curPage := (u.currentOffset / step) + 1
	if curPage > totalPages {
		curPage = totalPages
	}

	rangeStart := u.currentOffset + 1
	rangeEnd := u.nextFetchOffset
	if u.totalMatching == 0 || rangeEnd == 0 {
		u.pageLabel.SetText("ページ 1 / 1")
	} else {
		u.pageLabel.SetText(fmt.Sprintf("ページ %d / %d  (%d〜%d件 / 全%s件)",
			curPage, totalPages, rangeStart, rangeEnd, formatCommaInt(u.totalMatching)))
	}

	if busy {
		u.firstPageBtn.Disable()
		u.prevPageBtn.Disable()
		u.nextPageBtn.Disable()
		u.loadMoreBtn.Disable()
		return
	}

	if u.currentOffset > 0 {
		u.firstPageBtn.Enable()
		u.prevPageBtn.Enable()
	} else {
		u.firstPageBtn.Disable()
		u.prevPageBtn.Disable()
	}

	if u.totalMatching > 0 && u.nextFetchOffset < u.totalMatching {
		u.nextPageBtn.Enable()
		u.loadMoreBtn.Enable()
	} else {
		u.nextPageBtn.Disable()
		u.loadMoreBtn.Disable()
	}
}

func (u *AppUI) selectedSteamSort() int {
	if u.steamSortSelect == nil {
		return steam.SortRelevance
	}
	switch u.steamSortSelect.Selected {
	case "トップセラー":
		return steam.SortTopSellers
	case "新着トレンド":
		return steam.SortNewAndTrending
	case "発売日(新着順)":
		return steam.SortReleaseDate
	case "名前順":
		return steam.SortAlphabetical
	default:
		return steam.SortRelevance
	}
}

func (u *AppUI) selectedCatalogScope() steam.CatalogScope {
	if u.viewModeSelect == nil {
		return steam.CatalogScopeSales
	}
	switch u.viewModeSelect.Selected {
	case viewModeReleased:
		return steam.CatalogScopeReleased
	case viewModeComingSoon:
		return steam.CatalogScopeComingSoon
	case viewModeAll:
		return steam.CatalogScopeAll
	default:
		return steam.CatalogScopeSales
	}
}

func (u *AppUI) selectedEarlyAccessFilter() steam.EarlyAccessFilter {
	if u.earlyAccessSelect == nil {
		return steam.EarlyAccessFilterAll
	}
	switch u.earlyAccessSelect.Selected {
	case "早期アクセスのみ":
		return steam.EarlyAccessFilterOnly
	case "早期アクセス除外":
		return steam.EarlyAccessFilterExclude
	default:
		return steam.EarlyAccessFilterAll
	}
}

func (u *AppUI) selectedMinDiscount() int {
	s := strings.TrimSuffix(u.discountSelect.Selected, "%以上")
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return 1
	}
	return v
}

func (u *AppUI) selectedControllerFilter() steam.ControllerFilter {
	if u.controllerSelect == nil {
		return steam.ControllerFilterAll
	}
	switch u.controllerSelect.Selected {
	case "フルコントローラー":
		return steam.ControllerFilterFull
	case "コントローラー対応":
		return steam.ControllerFilterAny
	default:
		return steam.ControllerFilterAll
	}
}

func (u *AppUI) selectedVRFilter() steam.VRFilter {
	if u.vrSelect == nil {
		return steam.VRFilterAll
	}
	switch u.vrSelect.Selected {
	case "VR対応":
		return steam.VRFilterSupported
	case "VR専用":
		return steam.VRFilterOnly
	default:
		return steam.VRFilterAll
	}
}

func (u *AppUI) fetchPriceHistoryAsync(appIDs []int) {
	if len(appIDs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	fetched, err := u.steamCli.FetchPriceHistory(ctx, appIDs)
	if err != nil && len(fetched) == 0 {
		fyne.Do(func() {
			if cg, ok := u.currentSelected(); ok && containsInt(appIDs, cg.Game.AppID) {
				u.detailHistLowBadge.root.Hide()
				u.detailHistLowLabel.SetText("過去最安: 取得できませんでした (SteamDBボタンで確認できます)")
			}
		})
		return
	}

	fyne.Do(func() {
		if u.priceLowSelect != nil && u.priceLowSelect.Selected != "すべて" {
			u.applyFiltersAndSort()
		} else {
			u.gameList.Refresh()
		}
		if cg, ok := u.currentSelected(); ok && cg.Game.AppID == u.detailAppIDShown {
			u.updateDetailHistoricalLow(cg.Game)
		}
	})
}

func (u *AppUI) updateDetailHistoricalLow(g steam.GameItem) {
	hist, ok := u.steamCli.CachedPriceHistory(g.AppID)
	if !ok {
		u.detailHistLowBadge.root.Hide()
		u.detailHistLowLabel.SetText("過去最安: 取得中...")
		return
	}
	if hist == nil || !hist.HasData {
		u.detailHistLowBadge.root.Hide()
		u.detailHistLowLabel.SetText("過去最安: データなし (SteamDBで確認できます)")
		return
	}

	dateStr := hist.RecordedDateLabel()
	summary := fmt.Sprintf("過去最安: %s (最大 -%d%%", hist.FormattedLowestPrice(), hist.LowestDiscountPct)
	if dateStr != "" {
		summary += " / " + dateStr
	}
	summary += ")"

	switch hist.CompareCurrent(g.FinalPriceCents, g.DiscountPercent) {
	case steam.LowStatusNewRecord:
		u.detailHistLowBadge.Set("★ 過去最安更新!", histLowNewBg, badgeWhiteFg)
		u.detailHistLowBadge.root.Show()
		u.detailHistLowLabel.SetText(fmt.Sprintf("今回が過去最安を更新! (従来の最安: %s / 最大 -%d%%)", hist.FormattedLowestPrice(), hist.LowestDiscountPct))
	case steam.LowStatusMatch:
		u.detailHistLowBadge.Set("★ 過去最安タイ", histLowMatchBg, badgeWhiteFg)
		u.detailHistLowBadge.root.Show()
		u.detailHistLowLabel.SetText(summary)
	default:
		u.detailHistLowBadge.root.Hide()
		u.detailHistLowLabel.SetText(summary)
	}
}

func extractAppIDs(games []classifiedGame) []int {
	ids := make([]int, 0, len(games))
	for _, cg := range games {
		if cg.Game.AppID > 0 {
			ids = append(ids, cg.Game.AppID)
		}
	}
	return ids
}

func (u *AppUI) selectedFetchCount() int {
	s := strings.TrimSuffix(u.countSelect.Selected, "件")
	v, err := strconv.Atoi(s)
	if err != nil || v <= 0 {
		return 100
	}
	return v
}

func (u *AppUI) getOrLoadImage(rawURL string) image.Image {
	if rawURL == "" {
		return u.placeholder
	}
	if img, ok := u.imgCache.Get(rawURL); ok {
		return img
	}
	u.imgMu.RLock()
	inFlight := u.imgInFlight[rawURL]
	u.imgMu.RUnlock()

	if !inFlight {
		u.imgMu.Lock()
		if !u.imgInFlight[rawURL] {
			u.imgInFlight[rawURL] = true
			go u.downloadImage(rawURL)
		}
		u.imgMu.Unlock()
	}
	return u.placeholder
}

func (u *AppUI) loadLightboxImage(rawURL string) {
	if rawURL == "" {
		return
	}
	u.imgSem <- struct{}{}
	defer func() { <-u.imgSem }()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	b, err := u.steamCli.DownloadBytes(ctx, rawURL)
	if err != nil {
		return
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return
	}
	b = nil // release compressed bytes promptly

	fyne.Do(func() {
		if u.lightboxImg != nil && u.lightboxURL == rawURL {
			u.lightboxImg.Image = img
			u.lightboxImg.Refresh()
		}
	})
}

func (u *AppUI) downloadImage(rawURL string) {
	u.imgSem <- struct{}{}
	defer func() { <-u.imgSem }()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	b, err := u.steamCli.DownloadBytes(ctx, rawURL)
	if err != nil {
		u.imgMu.Lock()
		delete(u.imgInFlight, rawURL)
		u.imgMu.Unlock()
		return
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	b = nil
	if err != nil {
		u.imgMu.Lock()
		delete(u.imgInFlight, rawURL)
		u.imgMu.Unlock()
		return
	}

	// Downscale oversized images before storing in the shared thumbnail/preview LRU cache.
	img = downscaleImageToMaxWidth(img, maxCachedImageWidth)
	u.imgCache.Put(rawURL, img)

	u.imgMu.Lock()
	delete(u.imgInFlight, rawURL)
	u.imgMu.Unlock()

	fyne.Do(func() {
		u.gameList.Refresh()
		for i, m := range u.detailMedia {
			if m.ThumbURL == rawURL {
				if i == u.detailMediaIdx {
					u.detailPreview.SetImage(img)
				}
				if i < len(u.detailThumbs) {
					u.detailThumbs[i].SetImage(img)
				}
			}
		}
		if u.lightboxImg != nil && u.lightboxURL == rawURL {
			u.lightboxImg.Image = img
			u.lightboxImg.Refresh()
		}
		if u.showcaseWin != nil {
			l := u.showcaseWin.activeList()
			for _, it := range l.Items {
				if it.ThumbURL == rawURL {
					u.showcaseWin.scheduleRender()
					break
				}
			}
		}
	})
}

func (u *AppUI) openShowcaseWindow() {
	if u.showcaseWin != nil {
		u.showcaseWin.win.Show()
		u.showcaseWin.win.RequestFocus()
		return
	}
	u.showcaseWin = newShowcaseWindow(u)
	u.showcaseWin.win.Show()
}

// buildShowcaseItemFromGame converts a Steam GameItem into a showcase ListItem,
// automatically picking its top 2 most-used Japanese tags and status badges.
func (u *AppUI) buildShowcaseItemFromGame(g steam.GameItem) showcase.ListItem {
	var topTags [2]string
	picked := 0
	for _, tid := range g.TagIDs {
		if picked >= 2 {
			break
		}
		if name, ok := u.tagNameByID[tid]; ok && strings.TrimSpace(name) != "" {
			topTags[picked] = name
			picked++
		}
	}

	var badges []string
	if det, ok := u.steamCli.CachedAppDetails(g.AppID); ok && det != nil && det.SupportsJapanese {
		badges = append(badges, "日本語対応")
	}
	if hist, ok := u.steamCli.CachedPriceHistory(g.AppID); ok && hist != nil && hist.HasData {
		switch hist.CompareCurrent(g.FinalPriceCents, g.DiscountPercent) {
		case steam.LowStatusNewRecord:
			badges = append(badges, "最安更新")
		case steam.LowStatusMatch:
			badges = append(badges, "最安値")
		}
	}
	if g.ControllerSupported {
		badges = append(badges, "コントローラー対応")
	}
	if g.VRSupported {
		badges = append(badges, "VR対応")
	}
	if containsInt(g.TagIDs, 493) {
		badges = append(badges, "早期アクセス")
	}

	thumb := g.HeaderURL
	if thumb == "" {
		thumb = g.ThumbnailURL
	}
	origPrice := g.FormattedOriginal
	salePrice := g.FormattedFinal
	if g.DiscountPercent <= 0 {
		origPrice = ""
	}

	return showcase.ListItem{
		AppID:           g.AppID,
		Title:           g.Name,
		ThumbURL:        thumb,
		PrimaryTags:     topTags,
		OriginalPrice:   origPrice,
		SalePrice:       salePrice,
		DiscountPercent: g.DiscountPercent,
		Headline:        "",
		Body:            strings.TrimSpace(g.ShortDescription),
		Badges:          badges,
	}
}

func (u *AppUI) buildGameRowContextMenu(g steam.GameItem) *fyne.Menu {
	menuItems := []*fyne.MenuItem{
		fyne.NewMenuItem("＋リストに追加...", func() {
			u.promptAddGameToList(g)
		}),
	}

	if u.listStore != nil {
		recent := u.listStore.RecentListIndices(5)
		if len(recent) > 0 {
			menuItems = append(menuItems, fyne.NewMenuItemSeparator())
			for _, idx := range recent {
				targetIdx := idx
				listName := u.listStore.Lists[idx].Name
				menuItems = append(menuItems, fyne.NewMenuItem(fmt.Sprintf("「%s」へすぐ追加", listName), func() {
					u.quickAddGameToList(g, targetIdx)
				}))
			}
		}
	}

	menuItems = append(menuItems,
		fyne.NewMenuItemSeparator(),
		fyne.NewMenuItem("まとめ画像ウィンドウを開く", func() {
			u.openShowcaseWindow()
		}),
		fyne.NewMenuItem("Steam ストアを開く", func() {
			u.openExternalURL(g.StoreURL)
		}),
		fyne.NewMenuItem("SteamDB (最安履歴) を開く", func() {
			u.openExternalURL(fmt.Sprintf("https://steamdb.info/app/%d/", g.AppID))
		}),
		fyne.NewMenuItem("ストアURLをコピー", func() {
			u.fyneApp.Clipboard().SetContent(g.StoreURL)
			u.statusLabel.SetText("ストアURLをコピーしました")
		}),
		fyne.NewMenuItem("ゲーム名をコピー", func() {
			u.copyGameTitle(g)
		}),
	)

	copyDevItem := fyne.NewMenuItem("デベロッパー名をコピー", func() {
		u.copyDevelopers(g)
	})
	copyDevItem.Disabled = len(g.Developers) == 0
	copyPubItem := fyne.NewMenuItem("パブリッシャー名をコピー", func() {
		u.copyPublishers(g)
	})
	copyPubItem.Disabled = len(g.Publishers) == 0
	menuItems = append(menuItems, copyDevItem, copyPubItem)
	return fyne.NewMenu("", menuItems...)
}

func (u *AppUI) showGameRowContextMenu(idx int, ev *fyne.PointEvent) {
	if idx < 0 || idx >= len(u.filteredGames) || u.window == nil || u.window.Canvas() == nil {
		return
	}
	u.gameList.Select(idx)
	g := u.filteredGames[idx].Game

	pos := fyne.Position{}
	if ev != nil {
		pos = ev.AbsolutePosition
	}
	widget.ShowPopUpMenuAtPosition(u.buildGameRowContextMenu(g), u.window.Canvas(), pos)
}

func (u *AppUI) copyGameTitle(g steam.GameItem) {
	if strings.TrimSpace(g.Name) == "" {
		u.statusLabel.SetText("ゲーム名がありません")
		return
	}
	u.fyneApp.Clipboard().SetContent(g.Name)
	u.statusLabel.SetText("ゲーム名をコピーしました: " + g.Name)
}

func (u *AppUI) copyDevelopers(g steam.GameItem) {
	if len(g.Developers) == 0 {
		u.statusLabel.SetText("デベロッパー情報がありません")
		return
	}
	text := strings.Join(g.Developers, ", ")
	u.fyneApp.Clipboard().SetContent(text)
	u.statusLabel.SetText("デベロッパー名をコピーしました: " + text)
}

func (u *AppUI) copyPublishers(g steam.GameItem) {
	if len(g.Publishers) == 0 {
		u.statusLabel.SetText("パブリッシャー情報がありません")
		return
	}
	text := strings.Join(g.Publishers, ", ")
	u.fyneApp.Clipboard().SetContent(text)
	u.statusLabel.SetText("パブリッシャー名をコピーしました: " + text)
}

func (u *AppUI) quickAddGameToList(g steam.GameItem, targetIdx int) {
	if u.listStore == nil || targetIdx < 0 || targetIdx >= len(u.listStore.Lists) {
		return
	}
	item := u.buildShowcaseItemFromGame(g)
	target := u.listStore.Lists[targetIdx]
	_, replaced := target.AddItem(item)
	target.UpdatedAt = time.Now()
	if err := showcase.SaveStore(u.listsPath, u.listStore); err != nil {
		dialog.ShowError(err, u.window)
		return
	}
	if u.showcaseWin != nil {
		u.showcaseWin.notifyExternalListChange(targetIdx)
	}
	if replaced {
		u.statusLabel.SetText(fmt.Sprintf("「%s」をリスト「%s」で上書き更新しました (%d件)", g.Name, target.Name, len(target.Items)))
	} else {
		u.statusLabel.SetText(fmt.Sprintf("「%s」をリスト「%s」に登録しました (%d件)", g.Name, target.Name, len(target.Items)))
	}
}

func (u *AppUI) promptAddSelectedToList() {
	cg, ok := u.currentSelected()
	if !ok {
		return
	}
	u.promptAddGameToList(cg.Game)
}

func (u *AppUI) resolveGameTagNames(g steam.GameItem) []string {
	seen := make(map[string]bool, len(g.TagIDs))
	out := make([]string, 0, len(g.TagIDs))
	for _, tid := range g.TagIDs {
		if name, ok := u.tagNameByID[tid]; ok {
			name = strings.TrimSpace(name)
			if name != "" && !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

func (u *AppUI) promptAddGameToList(g steam.GameItem) {
	item := u.buildShowcaseItemFromGame(g)
	gameTags := u.resolveGameTagNames(g)

	if u.listStore == nil {
		u.listStore = &showcase.Store{}
	}
	if len(u.listStore.Lists) == 0 {
		u.listStore.Lists = append(u.listStore.Lists, showcase.NewNamedList("おすすめSteamセール"))
	}

	const createNewOpt = "+ 新しいリストを作成..."
	options := make([]string, 0, len(u.listStore.Lists)+1)
	for _, l := range u.listStore.Lists {
		options = append(options, l.Name)
	}
	options = append(options, createNewOpt)

	newNameEntry := newIMEEntry(u.window)
	newNameEntry.SetPlaceHolder("例: 2026・Steamオータムセール")
	newNameEntry.Hide()

	dupHintLbl := widget.NewLabel("")
	dupHintLbl.Wrapping = fyne.TextWrapBreak
	dupHintLbl.Importance = widget.LowImportance

	updateDupHint := func(sel string) {
		if sel == createNewOpt {
			dupHintLbl.SetText("")
			return
		}
		for _, l := range u.listStore.Lists {
			if l.Name != sel {
				continue
			}
			exists := false
			for _, it := range l.Items {
				if it.AppID == item.AppID && item.AppID > 0 {
					exists = true
					break
				}
			}
			if exists {
				if l.AllowDuplicates {
					dupHintLbl.SetText("※ このリストは重複許可ONのため、別の見出し・紹介文として追加されます。")
				} else {
					dupHintLbl.SetText("※ このリストに登録済みです（重複許可OFFのため、既存エントリーを上書き更新します）。")
				}
			} else {
				dupHintLbl.SetText("")
			}
			return
		}
	}

	listSel := widget.NewSelect(options, func(sel string) {
		if sel == createNewOpt {
			newNameEntry.Show()
		} else {
			newNameEntry.Hide()
		}
		updateDupHint(sel)
	})
	listSel.SetSelected(options[0])
	updateDupHint(options[0])

	tag1Entry := newIMESelectEntry(u.window, gameTags)
	tag1Entry.SetPlaceHolder("ゲームのタグから選択、または自由入力")
	tag1Entry.SetText(item.PrimaryTags[0])

	tag2Entry := newIMESelectEntry(u.window, gameTags)
	tag2Entry.SetPlaceHolder("ゲームのタグから選択、または自由入力")
	tag2Entry.SetText(item.PrimaryTags[1])

	headEntry := newIMEEntry(u.window)
	headEntry.SetPlaceHolder("見出し (後からまとめ画像ウィンドウでも編集できます)")

	bodyEntry := newMultiLineIMEEntry(u.window)
	bodyEntry.SetMinRowsVisible(3)
	bodyEntry.SetText(item.Body)

	badgePreview := strings.Join(item.Badges, ", ")
	if badgePreview == "" {
		badgePreview = "(なし)"
	}
	infoLbl := widget.NewLabel("自動検出バッジ: " + badgePreview)
	infoLbl.Wrapping = fyne.TextWrapBreak
	infoLbl.Importance = widget.LowImportance

	formItems := []*widget.FormItem{
		widget.NewFormItem("追加先リスト", listSel),
		widget.NewFormItem("新規リスト名", newNameEntry),
		widget.NewFormItem("主要タグ 1", tag1Entry),
		widget.NewFormItem("主要タグ 2", tag2Entry),
		widget.NewFormItem("見出し (任意)", headEntry),
		widget.NewFormItem("紹介本文 (任意)", bodyEntry),
		widget.NewFormItem("", infoLbl),
		widget.NewFormItem("", dupHintLbl),
	}

	d := dialog.NewForm("リストに追加: "+g.Name, "追加する", "キャンセル", formItems, func(confirmed bool) {
		if !confirmed {
			return
		}
		item.PrimaryTags[0] = strings.TrimSpace(tag1Entry.Text)
		item.PrimaryTags[1] = strings.TrimSpace(tag2Entry.Text)
		item.Headline = strings.TrimSpace(headEntry.Text)
		item.Body = strings.TrimSpace(bodyEntry.Text)

		targetIdx := 0
		if listSel.Selected == createNewOpt {
			newName := strings.TrimSpace(newNameEntry.Text)
			if newName == "" {
				newName = fmt.Sprintf("リスト %d", len(u.listStore.Lists)+1)
			}
			nl := showcase.NewNamedList(newName)
			u.listStore.Lists = append(u.listStore.Lists, nl)
			targetIdx = len(u.listStore.Lists) - 1
		} else {
			for i, l := range u.listStore.Lists {
				if l.Name == listSel.Selected {
					targetIdx = i
					break
				}
			}
		}

		target := u.listStore.Lists[targetIdx]
		_, replaced := target.AddItem(item)
		target.UpdatedAt = time.Now()
		if err := showcase.SaveStore(u.listsPath, u.listStore); err != nil {
			dialog.ShowError(err, u.window)
			return
		}

		if u.showcaseWin != nil {
			u.showcaseWin.notifyExternalListChange(targetIdx)
		}
		if replaced {
			u.statusLabel.SetText(fmt.Sprintf("「%s」をリスト「%s」で上書き更新しました (%d件)", g.Name, target.Name, len(target.Items)))
		} else {
			u.statusLabel.SetText(fmt.Sprintf("「%s」をリスト「%s」に登録しました (%d件)", g.Name, target.Name, len(target.Items)))
		}
	}, u.window)
	d.Resize(fyne.NewSize(560, 470))
	d.Show()
}

func makePlaceholderImage(w, h int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := color.RGBA{R: 32, G: 44, B: 58, A: 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, bg)
		}
	}
	return img
}

func joinOrDash(items []string) string {
	if len(items) == 0 {
		return "-"
	}
	return strings.Join(items, ", ")
}

func containsInt(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func formatCommaInt(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
