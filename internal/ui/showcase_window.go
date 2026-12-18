package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"steam-sale-checker/internal/showcase"
	"steam-sale-checker/internal/steam"
)

var presetStatusBadges = []string{
	"日本語対応",
	"最安値",
	"最安更新",
	"コントローラー対応",
	"VR対応",
	"早期アクセス",
}

// showcaseWindow manages the separate Showcase List & PNG Card Sheet Editor window.
type showcaseWindow struct {
	owner     *AppUI
	win       fyne.Window
	nmsBanner *nmsFooterBanner

	activeListIdx int
	activeItemIdx int
	loadingUI     bool

	renderMu      sync.Mutex
	renderedImg   *image.RGBA
	renderSeq     uint64

	// Top list selector bar
	listSelect      *widget.Select
	refreshPriceBtn *widget.Button
	statusLabel     *widget.Label

	// Left tab switcher (placed in Border top so hit-testing always stays above scrolled content)
	activeTabIdx int
	tabButtons   []*widget.Button
	tabContents  []fyne.CanvasObject
	tab1Scroll   *fastVScroll

	// Tab 1: Game items & commentary editor
	itemsList        *widget.List
	allowDupCheck    *widget.Check
	itemTitleEntry   *imeEntry
	itemTag1Entry    *imeEntry
	itemTag2Entry    *imeEntry
	itemOrigEntry    *imeEntry
	itemSaleEntry    *imeEntry
	itemHeadEntry    *imeEntry
	itemBodyEntry    *imeEntry
	itemBadgeChecks  map[string]*widget.Check
	itemCustomBadges *imeEntry

	// Tab 2: Sheet & card layout styles
	sheetTitleEntry  *imeEntry
	columnsSelect    *widget.Select
	cardWidthEntry   *imeEntry
	cardHeightEntry  *imeEntry
	outerPadEntry    *imeEntry
	outerBgEntry     *colorHexField
	gridGapXEntry    *imeEntry
	gridGapYEntry    *imeEntry
	cardBgEntry      *colorHexField
	cardRadiusEntry  *imeEntry
	cardShadowCheck  *widget.Check
	shadowBlurEntry  *imeEntry
	cardPadEntry     *imeEntry
	overflowSelect   *widget.Select
	thumbWidthEntry  *imeEntry
	thumbFitSelect   *widget.Select
	thumbGapEntry    *imeEntry

	// Tab 3: Price, Typography & Badge styles
	origModeSelect *widget.Select
	origBgEntry    *colorHexField
	origFgEntry    *colorHexField
	origBoldCheck  *widget.Check

	saleModeSelect *widget.Select
	saleBgEntry    *colorHexField
	saleFgEntry    *colorHexField
	saleBoldCheck  *widget.Check

	hdrFontSelect  *widget.Select
	hdrSizeEntry   *imeEntry
	hdrLineEntry   *imeEntry
	hdrColorEntry  *colorHexField

	titleFontSelect *widget.Select
	titleSizeEntry  *imeEntry
	titleLineEntry  *imeEntry
	titleColorEntry *colorHexField

	headFontSelect *widget.Select
	headSizeEntry  *imeEntry
	headLineEntry  *imeEntry
	headColorEntry *colorHexField

	bodyFontSelect *widget.Select
	bodySizeEntry  *imeEntry
	bodyLineEntry  *imeEntry
	bodyColorEntry *colorHexField

	badgePosVSelect  *widget.Select
	badgePosHSelect  *widget.Select
	badgeFontSelect  *widget.Select
	badgeSizeEntry   *imeEntry
	badgeRadiusEntry *imeEntry
	badgePadXEntry   *imeEntry
	badgePadYEntry   *imeEntry
	badgeGapEntry    *imeEntry

	badgeLabelJPEntry   *imeEntry
	badgeLabelLowEntry  *imeEntry
	badgeLabelNewEntry  *imeEntry
	badgeLabelCtrlEntry *imeEntry
	badgeLabelVREntry   *imeEntry
	badgeLabelEAEntry   *imeEntry

	badgeColorJPEntry     *colorHexField
	badgeColorLowEntry    *colorHexField
	badgeColorNewEntry    *colorHexField
	badgeColorCtrlEntry   *colorHexField
	badgeColorVREntry     *colorHexField
	badgeColorEAEntry     *colorHexField
	badgeColorCustomEntry *colorHexField

	badgeShowJPCheck     *widget.Check
	badgeShowLowCheck    *widget.Check
	badgeShowNewCheck    *widget.Check
	badgeShowCtrlCheck   *widget.Check
	badgeShowVRCheck     *widget.Check
	badgeShowEACheck     *widget.Check
	badgeShowCustomCheck *widget.Check

	// Right Preview Pane
	sampleCheck    *widget.Check
	exportPNGBtn   *widget.Button
	sizeInfoLabel  *widget.Label
	exportProgress *widget.ProgressBar
	exportStatus   *widget.Label
	exportBox      *fyne.Container
	previewImg     *canvas.Image
}

func newShowcaseWindow(owner *AppUI) *showcaseWindow {
	w := owner.fyneApp.NewWindow("まとめ画像・リスト作成 — SteamSaleChecker")
	w.Resize(fyne.NewSize(1460, 900))

	sw := &showcaseWindow{
		owner:           owner,
		win:             w,
		activeListIdx:   0,
		activeItemIdx:   -1,
		itemBadgeChecks: make(map[string]*widget.Check),
	}

	sw.ensureAtLeastOneList()
	sw.buildUI()
	sw.syncListSelector()
	sw.loadActiveListToUI()

	w.SetOnClosed(func() {
		owner.showcaseWin = nil
	})
	return sw
}

func (sw *showcaseWindow) ensureAtLeastOneList() {
	if sw.owner.listStore == nil {
		sw.owner.listStore = &showcase.Store{}
	}
	if len(sw.owner.listStore.Lists) == 0 {
		sw.owner.listStore.Lists = append(sw.owner.listStore.Lists, showcase.NewNamedList("おすすめSteamセール"))
		_ = showcase.SaveStore(sw.owner.listsPath, sw.owner.listStore)
	}
	if sw.activeListIdx < 0 || sw.activeListIdx >= len(sw.owner.listStore.Lists) {
		sw.activeListIdx = 0
	}
}

func (sw *showcaseWindow) activeList() *showcase.NamedList {
	sw.ensureAtLeastOneList()
	return sw.owner.listStore.Lists[sw.activeListIdx]
}

func (sw *showcaseWindow) saveStore() {
	if l := sw.activeList(); l != nil {
		l.UpdatedAt = time.Now()
	}
	if err := showcase.SaveStore(sw.owner.listsPath, sw.owner.listStore); err != nil {
		sw.statusLabel.SetText("保存エラー: " + err.Error())
		return
	}
	sw.statusLabel.SetText(fmt.Sprintf("保存しました (%s)", time.Now().Format("15:04:05")))
}

// notifyExternalListChange refreshes the editor when the main window adds a game to a list.
func (sw *showcaseWindow) notifyExternalListChange(targetListIdx int) {
	if targetListIdx >= 0 && targetListIdx < len(sw.owner.listStore.Lists) {
		sw.activeListIdx = targetListIdx
	}
	sw.syncListSelector()
	l := sw.activeList()
	if len(l.Items) > 0 {
		sw.activeItemIdx = len(l.Items) - 1
	} else {
		sw.activeItemIdx = -1
	}
	sw.loadActiveListToUI()
}

func (sw *showcaseWindow) buildUI() {
	fontOptions := showcase.AvailableFontNames()

	// === Top List Management Bar ===
	sw.listSelect = widget.NewSelect(nil, func(sel string) {
		if sw.loadingUI {
			return
		}
		for i, l := range sw.owner.listStore.Lists {
			if l.Name == sel {
				sw.activeListIdx = i
				sw.activeItemIdx = -1
				sw.loadActiveListToUI()
				break
			}
		}
	})

	newListBtn := widget.NewButtonWithIcon("新規作成", theme.ContentAddIcon(), func() {
		sw.promptNewList()
	})
	renameListBtn := widget.NewButton("名前変更", func() {
		sw.promptRenameList()
	})
	dupListBtn := widget.NewButton("複製", func() {
		sw.duplicateActiveList()
	})
	delListBtn := widget.NewButton("削除", func() {
		sw.deleteActiveList()
	})
	sw.refreshPriceBtn = widget.NewButtonWithIcon("価格を最新化", theme.ViewRefreshIcon(), func() {
		sw.promptRefreshListPrices()
	})
	saveBtn := widget.NewButtonWithIcon("保存", theme.DocumentSaveIcon(), func() {
		sw.applyAllUIToActiveList()
		sw.saveStore()
		sw.scheduleRender()
	})
	saveBtn.Importance = widget.HighImportance

	sw.statusLabel = widget.NewLabel("リストを編集してプレビュー確認・PNG保存できます")
	sw.statusLabel.Importance = widget.LowImportance

	topBar := container.NewVBox(
		container.NewBorder(
			nil, nil,
			container.NewHBox(widget.NewLabel("リスト:"), sw.listSelect, newListBtn, renameListBtn, dupListBtn, delListBtn),
			container.NewHBox(sw.refreshPriceBtn, saveBtn),
			nil,
		),
		sw.statusLabel,
		widget.NewSeparator(),
	)

	// === Tab 1: Registered Games & Text Editor ===
	sw.itemsList = widget.NewList(
		func() int { return len(sw.activeList().Items) },
		func() fyne.CanvasObject {
			lbl := widget.NewLabel("ゲーム名")
			lbl.Truncation = fyne.TextTruncateEllipsis
			return newListScrollWrapper(lbl, func() *widget.List { return sw.itemsList }, wheelScrollMultiplier)
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			items := sw.activeList().Items
			if id < 0 || id >= len(items) {
				return
			}
			it := items[id]
			if wrap, ok := obj.(*listScrollWrapper); ok {
				rowIdx := id
				wrap.onTapped = func() {
					sw.itemsList.Select(rowIdx)
				}
				if lbl, ok := wrap.content.(*widget.Label); ok {
					pricePart := it.SalePrice
					if pricePart == "" {
						pricePart = it.OriginalPrice
					}
					if strings.TrimSpace(it.Headline) != "" {
						lbl.SetText(fmt.Sprintf("%d. %s — %s [%s]", id+1, it.Title, it.Headline, pricePart))
					} else {
						lbl.SetText(fmt.Sprintf("%d. %s  [%s]", id+1, it.Title, pricePart))
					}
				}
			}
		},
	)
	sw.itemsList.OnSelected = func(id widget.ListItemID) {
		sw.activeItemIdx = id
		sw.loadActiveItemToUI()
	}

	moveUpBtn := widget.NewButton("↑ 上へ", func() { sw.moveActiveItem(-1) })
	moveDownBtn := widget.NewButton("↓ 下へ", func() { sw.moveActiveItem(1) })
	removeItemBtn := widget.NewButton("削除", func() { sw.removeActiveItem() })
	addSampleBtn := widget.NewButton("サンプル投入", func() {
		l := sw.activeList()
		l.Items = append(l.Items, showcase.SampleItems()...)
		sw.activeItemIdx = 0
		sw.saveStore()
		sw.loadActiveListToUI()
	})
	sw.allowDupCheck = widget.NewCheck("同じタイトルの重複追加を許可", func(checked bool) {
		if sw.loadingUI {
			return
		}
		sw.activeList().AllowDuplicates = checked
		sw.saveStore()
	})
	itemListActions := container.NewHBox(moveUpBtn, moveDownBtn, removeItemBtn, layout.NewSpacer(), addSampleBtn)

	sw.itemTitleEntry = newIMEEntry(sw.win)
	sw.itemTitleEntry.SetPlaceHolder("ゲームタイトル")
	sw.itemTag1Entry = newIMEEntry(sw.win)
	sw.itemTag1Entry.SetPlaceHolder("主要タグ1 (例: アクション)")
	sw.itemTag2Entry = newIMEEntry(sw.win)
	sw.itemTag2Entry.SetPlaceHolder("主要タグ2 (例: ローグライク)")
	sw.itemOrigEntry = newASCIIEntry(sw.win)
	sw.itemOrigEntry.SetPlaceHolder("元価格 (例: ¥7,590)")
	sw.itemSaleEntry = newASCIIEntry(sw.win)
	sw.itemSaleEntry.SetPlaceHolder("セール価格 (例: ¥5,085)")
	sw.itemHeadEntry = newIMEEntry(sw.win)
	sw.itemHeadEntry.SetPlaceHolder("見出し (例: 二人のスパイダーマンで街を救え！)")
	sw.itemBodyEntry = newMultiLineIMEEntry(sw.win)
	sw.itemBodyEntry.SetMinRowsVisible(4)
	sw.itemBodyEntry.SetPlaceHolder("紹介本文を入力してください...")

	badgeCheckObjs := make([]fyne.CanvasObject, 0, len(presetStatusBadges))
	for _, bName := range presetStatusBadges {
		chk := widget.NewCheck(bName, func(_ bool) {
			if !sw.loadingUI {
				sw.applyItemEditsAndPreview()
			}
		})
		sw.itemBadgeChecks[bName] = chk
		badgeCheckObjs = append(badgeCheckObjs, chk)
	}
	badgeChecksFlow := container.New(newFlowWrapLayout(6, 2, 420), badgeCheckObjs...)

	sw.itemCustomBadges = newIMEEntry(sw.win)
	sw.itemCustomBadges.SetPlaceHolder("追加タグ (カンマ区切り、例: 神ゲー, 協力プレイ)")

	applyItemBtn := widget.NewButtonWithIcon("ゲーム内容を反映・保存", theme.ConfirmIcon(), func() {
		sw.applyItemEditsAndPreview()
		sw.saveStore()
	})
	applyItemBtn.Importance = widget.HighImportance

	itemEditorForm := container.NewVBox(
		widget.NewLabelWithStyle("選択中ゲームの編集", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		widget.NewLabel("タイトル:"),
		sw.itemTitleEntry,
		container.NewGridWithColumns(2,
			container.NewVBox(widget.NewLabel("主要タグ 1:"), sw.itemTag1Entry),
			container.NewVBox(widget.NewLabel("主要タグ 2:"), sw.itemTag2Entry),
		),
		container.NewGridWithColumns(2,
			container.NewVBox(widget.NewLabel("元価格:"), sw.itemOrigEntry),
			container.NewVBox(widget.NewLabel("新価格:"), sw.itemSaleEntry),
		),
		widget.NewLabel("ステータスバッジ (タグ):"),
		badgeChecksFlow,
		sw.itemCustomBadges,
		widget.NewLabel("見出し:"),
		sw.itemHeadEntry,
		widget.NewLabel("本文:"),
		sw.itemBodyEntry,
		applyItemBtn,
	)

	topListPane := container.New(layout.NewCustomPaddedLayout(6, 4, 8, 8),
		container.NewBorder(
			container.NewVBox(
				widget.NewLabelWithStyle("登録済みゲーム一覧 (メイン画面の「リストに追加」から追加)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
				sw.allowDupCheck,
				itemListActions,
			),
			nil, nil, nil,
			sw.itemsList,
		),
	)

	sw.tab1Scroll = newFastVScroll(container.New(layout.NewCustomPaddedLayout(6, 14, 8, 12), itemEditorForm), wheelScrollMultiplier)
	tab1Content := container.NewVSplit(topListPane, sw.tab1Scroll)
	tab1Content.Offset = 0.28

	// === Tab 2: Sheet & Card Layout Styles ===
	onStyleChange := func() {
		if sw.loadingUI {
			return
		}
		sw.applyStyleUIToActiveList()
		sw.scheduleRender()
	}

	sw.sheetTitleEntry = newIMEEntry(sw.win)
	sw.sheetTitleEntry.SetPlaceHolder("画像上部のタイトル (空欄ならリスト名を使用)")
	sw.sheetTitleEntry.OnChanged = func(_ string) { onStyleChange() }

	defStyle := showcase.DefaultSheetStyle()
	sw.columnsSelect = widget.NewSelect([]string{"1列", "2列", "3列", "4列", "5列", "6列"}, func(_ string) { onStyleChange() })
	sw.cardWidthEntry = newNumEntry(sw.win, onStyleChange)
	sw.cardHeightEntry = newNumEntry(sw.win, onStyleChange)
	sw.outerPadEntry = newNumEntry(sw.win, onStyleChange)
	sw.outerBgEntry = newHexEntry(sw.win, defStyle.OuterBgColor, onStyleChange)
	sw.gridGapXEntry = newNumEntry(sw.win, onStyleChange)
	sw.gridGapYEntry = newNumEntry(sw.win, onStyleChange)
	sw.cardBgEntry = newHexEntry(sw.win, defStyle.CardBgColor, onStyleChange)
	sw.cardRadiusEntry = newNumEntry(sw.win, onStyleChange)
	sw.cardShadowCheck = widget.NewCheck("カードのシャドウを表示", func(_ bool) { onStyleChange() })
	sw.shadowBlurEntry = newNumEntry(sw.win, onStyleChange)
	sw.cardPadEntry = newNumEntry(sw.win, onStyleChange)
	sw.overflowSelect = widget.NewSelect([]string{"はみ出しをカット (クリップ)", "内側に収める (インセット)"}, func(_ string) { onStyleChange() })
	sw.thumbWidthEntry = newNumEntry(sw.win, onStyleChange)
	sw.thumbFitSelect = widget.NewSelect([]string{"枠いっぱいに拡大 (はみ出しカット)", "サムネイル幅に合わせて縮小 (全体表示)"}, func(_ string) { onStyleChange() })
	sw.thumbGapEntry = newNumEntry(sw.win, onStyleChange)

	tab2Content := newFastVScroll(container.New(layout.NewCustomPaddedLayout(6, 14, 8, 12),
		container.NewVBox(
			widget.NewLabelWithStyle("全体レイアウト", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			widget.NewLabel("シート見出し (画像上部タイトル):"),
			sw.sheetTitleEntry,
			container.NewGridWithColumns(2,
				labeledField("グリッド列数:", sw.columnsSelect),
				labeledField("全体のパディング (px):", sw.outerPadEntry),
			),
			container.NewGridWithColumns(2,
				labeledField("全体の背景色 (HEX):", sw.outerBgEntry.Object()),
				labeledField("カードの背景色 (HEX):", sw.cardBgEntry.Object()),
			),
			container.NewGridWithColumns(2,
				labeledField("グリッド横 gap (px):", sw.gridGapXEntry),
				labeledField("グリッド縦 gap (px):", sw.gridGapYEntry),
			),
			widget.NewSeparator(),
			widget.NewLabelWithStyle("カード・角丸・シャドウ設定", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewGridWithColumns(2,
				labeledField("カード幅 (px):", sw.cardWidthEntry),
				labeledField("カード高さ (px):", sw.cardHeightEntry),
			),
			container.NewGridWithColumns(2,
				labeledField("角丸半径 (px):", sw.cardRadiusEntry),
				labeledField("コンポーネント全体パディング (px):", sw.cardPadEntry),
			),
			labeledField("角丸部分のはみ出し処理:", sw.overflowSelect),
			container.NewGridWithColumns(2,
				sw.cardShadowCheck,
				labeledField("シャドウ広がり (px):", sw.shadowBlurEntry),
			),
			widget.NewSeparator(),
			widget.NewLabelWithStyle("サムネイル設定", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewGridWithColumns(2,
				labeledField("サムネイル幅 (px):", sw.thumbWidthEntry),
				labeledField("サムネイルと文章のパディング (px):", sw.thumbGapEntry),
			),
			labeledField("サムネイル表示方法:", sw.thumbFitSelect),
		),
	), wheelScrollMultiplier)

	// === Tab 3: Price, Typography & Status Badge Styles ===
	priceModeOpts := []string{"そのまま", "斜線", "取り消し線"}
	sw.origModeSelect = widget.NewSelect(priceModeOpts, func(_ string) { onStyleChange() })
	sw.origBgEntry = newHexEntry(sw.win, defStyle.OrigPriceStyle.BgColor, onStyleChange)
	sw.origFgEntry = newHexEntry(sw.win, defStyle.OrigPriceStyle.TextColor, onStyleChange)
	sw.origBoldCheck = widget.NewCheck("太字", func(_ bool) { onStyleChange() })

	sw.saleModeSelect = widget.NewSelect(priceModeOpts, func(_ string) { onStyleChange() })
	sw.saleBgEntry = newHexEntry(sw.win, defStyle.SalePriceStyle.BgColor, onStyleChange)
	sw.saleFgEntry = newHexEntry(sw.win, defStyle.SalePriceStyle.TextColor, onStyleChange)
	sw.saleBoldCheck = widget.NewCheck("太字", func(_ bool) { onStyleChange() })

	sw.hdrFontSelect, sw.hdrSizeEntry, sw.hdrLineEntry, sw.hdrColorEntry = newTextStyleControls(sw.win, fontOptions, defStyle.HeaderStyle.Color, onStyleChange)
	sw.titleFontSelect, sw.titleSizeEntry, sw.titleLineEntry, sw.titleColorEntry = newTextStyleControls(sw.win, fontOptions, defStyle.TitleStyle.Color, onStyleChange)
	sw.headFontSelect, sw.headSizeEntry, sw.headLineEntry, sw.headColorEntry = newTextStyleControls(sw.win, fontOptions, defStyle.HeadingStyle.Color, onStyleChange)
	sw.bodyFontSelect, sw.bodySizeEntry, sw.bodyLineEntry, sw.bodyColorEntry = newTextStyleControls(sw.win, fontOptions, defStyle.BodyStyle.Color, onStyleChange)

	sw.badgePosVSelect = widget.NewSelect([]string{"上部", "下部"}, func(_ string) { onStyleChange() })
	sw.badgePosHSelect = widget.NewSelect([]string{"左側", "右側"}, func(_ string) { onStyleChange() })
	sw.badgeFontSelect = widget.NewSelect(fontOptions, func(_ string) { onStyleChange() })
	sw.badgeSizeEntry = newNumEntry(sw.win, onStyleChange)
	sw.badgeRadiusEntry = newNumEntry(sw.win, onStyleChange)
	sw.badgePadXEntry = newNumEntry(sw.win, onStyleChange)
	sw.badgePadYEntry = newNumEntry(sw.win, onStyleChange)
	sw.badgeGapEntry = newNumEntry(sw.win, onStyleChange)

	newBadgeLabelEntry := func(placeholder string) *imeEntry {
		e := newIMEEntry(sw.win)
		e.SetPlaceHolder(placeholder)
		e.OnChanged = func(_ string) { onStyleChange() }
		return e
	}
	sw.badgeLabelJPEntry = newBadgeLabelEntry("日本語対応 (例: 日本語)")
	sw.badgeLabelLowEntry = newBadgeLabelEntry("最安値 (例: 最安)")
	sw.badgeLabelNewEntry = newBadgeLabelEntry("最安更新 (例: 更新)")
	sw.badgeLabelCtrlEntry = newBadgeLabelEntry("コントローラー対応 (例: PAD)")
	sw.badgeLabelVREntry = newBadgeLabelEntry("VR対応 (例: VR)")
	sw.badgeLabelEAEntry = newBadgeLabelEntry("早期アクセス (例: EA)")

	sw.badgeColorJPEntry = newHexEntry(sw.win, defStyle.BadgeStyle.Colors.Japanese, onStyleChange)
	sw.badgeColorLowEntry = newHexEntry(sw.win, defStyle.BadgeStyle.Colors.Lowest, onStyleChange)
	sw.badgeColorNewEntry = newHexEntry(sw.win, defStyle.BadgeStyle.Colors.NewLow, onStyleChange)
	sw.badgeColorCtrlEntry = newHexEntry(sw.win, defStyle.BadgeStyle.Colors.Controller, onStyleChange)
	sw.badgeColorVREntry = newHexEntry(sw.win, defStyle.BadgeStyle.Colors.VR, onStyleChange)
	sw.badgeColorEAEntry = newHexEntry(sw.win, defStyle.BadgeStyle.Colors.EarlyAccess, onStyleChange)
	sw.badgeColorCustomEntry = newHexEntry(sw.win, defStyle.BadgeStyle.Colors.Custom, onStyleChange)

	sw.badgeShowJPCheck = widget.NewCheck("日本語対応", func(_ bool) { onStyleChange() })
	sw.badgeShowLowCheck = widget.NewCheck("最安値", func(_ bool) { onStyleChange() })
	sw.badgeShowNewCheck = widget.NewCheck("最安更新", func(_ bool) { onStyleChange() })
	sw.badgeShowCtrlCheck = widget.NewCheck("コントローラー対応", func(_ bool) { onStyleChange() })
	sw.badgeShowVRCheck = widget.NewCheck("VR対応", func(_ bool) { onStyleChange() })
	sw.badgeShowEACheck = widget.NewCheck("早期アクセス", func(_ bool) { onStyleChange() })
	sw.badgeShowCustomCheck = widget.NewCheck("自由追加タグ", func(_ bool) { onStyleChange() })
	badgeShowFlow := container.New(newFlowWrapLayout(6, 2, 420),
		sw.badgeShowJPCheck,
		sw.badgeShowLowCheck,
		sw.badgeShowNewCheck,
		sw.badgeShowCtrlCheck,
		sw.badgeShowVRCheck,
		sw.badgeShowEACheck,
		sw.badgeShowCustomCheck,
	)

	resetStyleBtn := widget.NewButton("スタイルを初期値に戻す", func() {
		sw.activeList().Style = showcase.DefaultSheetStyle()
		sw.loadStyleToUI(sw.activeList().Style)
		sw.scheduleRender()
	})

	tab3Content := newFastVScroll(container.New(layout.NewCustomPaddedLayout(6, 14, 8, 12),
		container.NewVBox(
			widget.NewLabelWithStyle("元価格スタイル (背景に transparent 指定で透過)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewGridWithColumns(2,
				labeledField("表示方法:", sw.origModeSelect),
				container.NewCenter(sw.origBoldCheck),
			),
			container.NewGridWithColumns(2,
				labeledField("背景色 (基本灰色):", sw.origBgEntry.Object()),
				labeledField("文字色 (基本黒):", sw.origFgEntry.Object()),
			),
			widget.NewSeparator(),
			widget.NewLabelWithStyle("新価格スタイル", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewGridWithColumns(2,
				labeledField("表示方法:", sw.saleModeSelect),
				container.NewCenter(sw.saleBoldCheck),
			),
			container.NewGridWithColumns(2,
				labeledField("背景色 (基本緑色):", sw.saleBgEntry.Object()),
				labeledField("文字色 (基本白):", sw.saleFgEntry.Object()),
			),
			widget.NewSeparator(),
			buildTextStyleSection("シート上部タイトル", sw.hdrFontSelect, sw.hdrSizeEntry, sw.hdrLineEntry, sw.hdrColorEntry),
			buildTextStyleSection("ゲームタイトル", sw.titleFontSelect, sw.titleSizeEntry, sw.titleLineEntry, sw.titleColorEntry),
			buildTextStyleSection("見出し", sw.headFontSelect, sw.headSizeEntry, sw.headLineEntry, sw.headColorEntry),
			buildTextStyleSection("本文", sw.bodyFontSelect, sw.bodySizeEntry, sw.bodyLineEntry, sw.bodyColorEntry),
			widget.NewSeparator(),
			widget.NewLabelWithStyle("ステータスバッジ (タグ) スタイル", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewGridWithColumns(2,
				labeledField("縦位置:", sw.badgePosVSelect),
				labeledField("横位置:", sw.badgePosHSelect),
			),
			container.NewGridWithColumns(2,
				labeledField("フォント:", sw.badgeFontSelect),
				labeledField("文字サイズ (px):", sw.badgeSizeEntry),
			),
			container.NewGridWithColumns(2,
				labeledField("角丸 (px):", sw.badgeRadiusEntry),
				labeledField("タグ間隔 gap (px):", sw.badgeGapEntry),
			),
			container.NewGridWithColumns(2,
				labeledField("開始パディング X (px):", sw.badgePadXEntry),
				labeledField("開始パディング Y (px):", sw.badgePadYEntry),
			),
			widget.NewLabelWithStyle("ステータスバッジの表示 / 非表示 (全体設定)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			badgeShowFlow,
			widget.NewLabelWithStyle("ステータスバッジの表示ラベル ＆ 背景色 (HEX)", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
			container.NewGridWithColumns(2,
				labeledField("日本語対応の表記:", sw.badgeLabelJPEntry),
				labeledField("日本語対応の背景色:", sw.badgeColorJPEntry.Object()),
			),
			container.NewGridWithColumns(2,
				labeledField("最安値の表記 (例: 最安):", sw.badgeLabelLowEntry),
				labeledField("最安値の背景色:", sw.badgeColorLowEntry.Object()),
			),
			container.NewGridWithColumns(2,
				labeledField("最安更新の表記:", sw.badgeLabelNewEntry),
				labeledField("最安更新の背景色:", sw.badgeColorNewEntry.Object()),
			),
			container.NewGridWithColumns(2,
				labeledField("コントローラー対応の表記:", sw.badgeLabelCtrlEntry),
				labeledField("コントローラー対応の背景色:", sw.badgeColorCtrlEntry.Object()),
			),
			container.NewGridWithColumns(2,
				labeledField("VR対応の表記:", sw.badgeLabelVREntry),
				labeledField("VR対応の背景色:", sw.badgeColorVREntry.Object()),
			),
			container.NewGridWithColumns(2,
				labeledField("早期アクセスの表記:", sw.badgeLabelEAEntry),
				labeledField("早期アクセスの背景色:", sw.badgeColorEAEntry.Object()),
			),
			labeledField("自由追加タグの背景色 (HEX):", sw.badgeColorCustomEntry.Object()),
			widget.NewSeparator(),
			resetStyleBtn,
		),
	), wheelScrollMultiplier)

	tabLabels := []string{"ゲーム・文章", "全体・カード", "価格・文字・タグ"}
	sw.tabContents = []fyne.CanvasObject{tab1Content, tab2Content, tab3Content}
	sw.tabButtons = make([]*widget.Button, len(tabLabels))

	selectTab := func(idx int) {
		sw.activeTabIdx = idx
		for i, c := range sw.tabContents {
			if i == idx {
				c.Show()
				sw.tabButtons[i].Importance = widget.HighImportance
			} else {
				c.Hide()
				sw.tabButtons[i].Importance = widget.LowImportance
			}
			sw.tabButtons[i].Refresh()
		}
	}

	tabBtnObjs := make([]fyne.CanvasObject, len(tabLabels))
	for i, lbl := range tabLabels {
		idx := i
		btn := widget.NewButton(lbl, func() {
			selectTab(idx)
		})
		sw.tabButtons[i] = btn
		tabBtnObjs[i] = btn
	}
	selectTab(0)

	tabBar := container.NewVBox(
		container.New(layout.NewCustomPaddedLayout(4, 4, 6, 6), container.NewGridWithColumns(3, tabBtnObjs...)),
		widget.NewSeparator(),
	)
	tabBody := container.NewStack(tab1Content, tab2Content, tab3Content)
	// container.NewBorder appends top (tabBar) AFTER center (tabBody), guaranteeing tabBar
	// always receives mouse clicks first even when child widgets inside a scroll container scroll up.
	leftTabs := container.NewBorder(tabBar, nil, nil, nil, tabBody)

	// === Right Live Preview & Export Pane ===
	sw.sampleCheck = widget.NewCheck("サンプル表示", func(_ bool) {
		if !sw.loadingUI {
			sw.scheduleRender()
		}
	})
	refreshPrevBtn := widget.NewButtonWithIcon("プレビュー更新", theme.ViewRefreshIcon(), func() {
		sw.applyAllUIToActiveList()
		sw.scheduleRender()
	})
	sw.exportPNGBtn = widget.NewButtonWithIcon("PNGで保存", theme.DocumentSaveIcon(), func() {
		sw.exportPNG()
	})
	sw.exportPNGBtn.Importance = widget.HighImportance

	sw.sizeInfoLabel = widget.NewLabel("画像サイズ: -")
	sw.sizeInfoLabel.TextStyle = fyne.TextStyle{Bold: true}

	sw.exportProgress = widget.NewProgressBar()
	sw.exportProgress.Min = 0
	sw.exportProgress.Max = 1
	sw.exportStatus = widget.NewLabel("")
	sw.exportStatus.Importance = widget.MediumImportance
	sw.exportBox = container.NewVBox(
		container.NewBorder(nil, nil, sw.exportStatus, nil, sw.exportProgress),
	)
	sw.exportBox.Hide()

	previewBar := container.NewVBox(
		container.NewBorder(
			nil, nil,
			container.NewHBox(sw.sampleCheck, refreshPrevBtn),
			sw.exportPNGBtn,
			container.NewCenter(sw.sizeInfoLabel),
		),
		sw.exportBox,
		widget.NewSeparator(),
	)

	sw.previewImg = canvas.NewImageFromImage(makePlaceholderImage(800, 450))
	sw.previewImg.FillMode = canvas.ImageFillContain
	sw.previewImg.SetMinSize(fyne.NewSize(640, 480))

	previewBg := canvas.NewRectangle(color.NRGBA{R: 14, G: 18, B: 24, A: 255})
	previewCanvas := container.NewStack(previewBg, container.New(layout.NewCustomPaddedLayout(10, 10, 10, 10), sw.previewImg))

	rightPane := container.NewBorder(previewBar, nil, nil, nil, previewCanvas)

	split := container.NewHSplit(leftTabs, rightPane)
	split.Offset = 0.38

	sw.nmsBanner = newNMSFooterBanner(sw.owner.isDark, sw.owner.openExternalURL)
	root := container.NewBorder(topBar, sw.nmsBanner.Root(), nil, nil, split)
	sw.win.SetContent(root)
}

func (sw *showcaseWindow) syncListSelector() {
	sw.ensureAtLeastOneList()
	names := make([]string, 0, len(sw.owner.listStore.Lists))
	for _, l := range sw.owner.listStore.Lists {
		names = append(names, l.Name)
	}
	sw.loadingUI = true
	sw.listSelect.Options = names
	sw.listSelect.SetSelected(sw.activeList().Name)
	sw.listSelect.Refresh()
	sw.loadingUI = false
}

func (sw *showcaseWindow) loadActiveListToUI() {
	l := sw.activeList()
	l.Style.Normalize()

	sw.loadingUI = true
	sw.allowDupCheck.SetChecked(l.AllowDuplicates)
	sw.sheetTitleEntry.SetText(l.SheetTitle)
	sw.loadStyleToUI(l.Style)
	sw.sampleCheck.SetChecked(len(l.Items) == 0)
	sw.loadingUI = false

	sw.itemsList.Refresh()
	if len(l.Items) > 0 {
		if sw.activeItemIdx < 0 || sw.activeItemIdx >= len(l.Items) {
			sw.activeItemIdx = 0
		}
		sw.itemsList.Select(sw.activeItemIdx)
	} else {
		sw.activeItemIdx = -1
		sw.itemsList.UnselectAll()
	}
	sw.loadActiveItemToUI()
	sw.scheduleRender()
}

func (sw *showcaseWindow) loadActiveItemToUI() {
	sw.loadingUI = true
	defer func() { sw.loadingUI = false }()

	l := sw.activeList()
	if sw.activeItemIdx < 0 || sw.activeItemIdx >= len(l.Items) {
		sw.itemTitleEntry.SetText("")
		sw.itemTag1Entry.SetText("")
		sw.itemTag2Entry.SetText("")
		sw.itemOrigEntry.SetText("")
		sw.itemSaleEntry.SetText("")
		sw.itemHeadEntry.SetText("")
		sw.itemBodyEntry.SetText("")
		sw.itemCustomBadges.SetText("")
		for _, chk := range sw.itemBadgeChecks {
			chk.SetChecked(false)
		}
		return
	}

	it := l.Items[sw.activeItemIdx]
	sw.itemTitleEntry.SetText(it.Title)
	sw.itemTag1Entry.SetText(it.PrimaryTags[0])
	sw.itemTag2Entry.SetText(it.PrimaryTags[1])
	sw.itemOrigEntry.SetText(it.OriginalPrice)
	sw.itemSaleEntry.SetText(it.SalePrice)
	sw.itemHeadEntry.SetText(it.Headline)
	sw.itemBodyEntry.SetText(it.Body)

	presetSet := make(map[string]bool, len(presetStatusBadges))
	for _, p := range presetStatusBadges {
		presetSet[p] = true
		sw.itemBadgeChecks[p].SetChecked(false)
	}
	var custom []string
	for _, b := range it.Badges {
		b = strings.TrimSpace(b)
		if b == "" {
			continue
		}
		if presetSet[b] {
			sw.itemBadgeChecks[b].SetChecked(true)
		} else {
			custom = append(custom, b)
		}
	}
	sw.itemCustomBadges.SetText(strings.Join(custom, ", "))
}

func (sw *showcaseWindow) applyItemEditsAndPreview() {
	l := sw.activeList()
	if sw.activeItemIdx < 0 || sw.activeItemIdx >= len(l.Items) {
		return
	}
	it := &l.Items[sw.activeItemIdx]
	it.Title = strings.TrimSpace(sw.itemTitleEntry.Text)
	it.PrimaryTags[0] = strings.TrimSpace(sw.itemTag1Entry.Text)
	it.PrimaryTags[1] = strings.TrimSpace(sw.itemTag2Entry.Text)
	it.OriginalPrice = strings.TrimSpace(sw.itemOrigEntry.Text)
	it.SalePrice = strings.TrimSpace(sw.itemSaleEntry.Text)
	it.Headline = strings.TrimSpace(sw.itemHeadEntry.Text)
	it.Body = strings.TrimSpace(sw.itemBodyEntry.Text)

	var badges []string
	for _, p := range presetStatusBadges {
		if chk, ok := sw.itemBadgeChecks[p]; ok && chk.Checked {
			badges = append(badges, p)
		}
	}
	for _, tok := range strings.Split(sw.itemCustomBadges.Text, ",") {
		tok = strings.TrimSpace(tok)
		if tok != "" {
			badges = append(badges, tok)
		}
	}
	it.Badges = badges

	sw.itemsList.Refresh()
	sw.scheduleRender()
}

func (sw *showcaseWindow) loadStyleToUI(st showcase.SheetStyle) {
	st.Normalize()
	sw.columnsSelect.SetSelected(fmt.Sprintf("%d列", st.Columns))
	sw.cardWidthEntry.SetText(strconv.Itoa(st.CardWidth))
	sw.cardHeightEntry.SetText(strconv.Itoa(st.CardHeight))
	sw.outerPadEntry.SetText(strconv.Itoa(st.OuterPadding))
	sw.outerBgEntry.SetText(st.OuterBgColor)
	sw.gridGapXEntry.SetText(strconv.Itoa(st.GridGapX))
	sw.gridGapYEntry.SetText(strconv.Itoa(st.GridGapY))
	sw.cardBgEntry.SetText(st.CardBgColor)
	sw.cardRadiusEntry.SetText(strconv.Itoa(st.CardRadius))
	sw.cardShadowCheck.SetChecked(st.CardShadow)
	sw.shadowBlurEntry.SetText(strconv.Itoa(st.CardShadowBlur))
	sw.cardPadEntry.SetText(strconv.Itoa(st.CardPadding))
	if st.CornerOverflow == showcase.OverflowInset {
		sw.overflowSelect.SetSelected("内側に収める (インセット)")
	} else {
		sw.overflowSelect.SetSelected("はみ出しをカット (クリップ)")
	}
	sw.thumbWidthEntry.SetText(strconv.Itoa(st.ThumbWidth))
	if st.ThumbFit == showcase.ThumbFitWidth {
		sw.thumbFitSelect.SetSelected("サムネイル幅に合わせて縮小 (全体表示)")
	} else {
		sw.thumbFitSelect.SetSelected("枠いっぱいに拡大 (はみ出しカット)")
	}
	sw.thumbGapEntry.SetText(strconv.Itoa(st.ThumbTextGap))

	sw.origModeSelect.SetSelected(priceModeToLabel(st.OrigPriceStyle.DisplayMode))
	sw.origBgEntry.SetText(st.OrigPriceStyle.BgColor)
	sw.origFgEntry.SetText(st.OrigPriceStyle.TextColor)
	sw.origBoldCheck.SetChecked(st.OrigPriceStyle.Bold)

	sw.saleModeSelect.SetSelected(priceModeToLabel(st.SalePriceStyle.DisplayMode))
	sw.saleBgEntry.SetText(st.SalePriceStyle.BgColor)
	sw.saleFgEntry.SetText(st.SalePriceStyle.TextColor)
	sw.saleBoldCheck.SetChecked(st.SalePriceStyle.Bold)

	setTextStyleControls(st.HeaderStyle, sw.hdrFontSelect, sw.hdrSizeEntry, sw.hdrLineEntry, sw.hdrColorEntry)
	setTextStyleControls(st.TitleStyle, sw.titleFontSelect, sw.titleSizeEntry, sw.titleLineEntry, sw.titleColorEntry)
	setTextStyleControls(st.HeadingStyle, sw.headFontSelect, sw.headSizeEntry, sw.headLineEntry, sw.headColorEntry)
	setTextStyleControls(st.BodyStyle, sw.bodyFontSelect, sw.bodySizeEntry, sw.bodyLineEntry, sw.bodyColorEntry)

	if st.BadgeStyle.PosV == showcase.BadgePosBottom {
		sw.badgePosVSelect.SetSelected("下部")
	} else {
		sw.badgePosVSelect.SetSelected("上部")
	}
	if st.BadgeStyle.PosH == showcase.BadgePosLeft {
		sw.badgePosHSelect.SetSelected("左側")
	} else {
		sw.badgePosHSelect.SetSelected("右側")
	}
	selectOrFirst(sw.badgeFontSelect, st.BadgeStyle.FontName)
	sw.badgeSizeEntry.SetText(formatFloat(st.BadgeStyle.FontSize))
	sw.badgeRadiusEntry.SetText(strconv.Itoa(st.BadgeStyle.CornerRadius))
	sw.badgePadXEntry.SetText(strconv.Itoa(st.BadgeStyle.StartPadX))
	sw.badgePadYEntry.SetText(strconv.Itoa(st.BadgeStyle.StartPadY))
	sw.badgeGapEntry.SetText(strconv.Itoa(st.BadgeStyle.Gap))
	sw.badgeLabelJPEntry.SetText(st.BadgeStyle.Labels.Japanese)
	sw.badgeLabelLowEntry.SetText(st.BadgeStyle.Labels.Lowest)
	sw.badgeLabelNewEntry.SetText(st.BadgeStyle.Labels.NewLow)
	sw.badgeLabelCtrlEntry.SetText(st.BadgeStyle.Labels.Controller)
	sw.badgeLabelVREntry.SetText(st.BadgeStyle.Labels.VR)
	sw.badgeLabelEAEntry.SetText(st.BadgeStyle.Labels.EarlyAccess)
	sw.badgeColorJPEntry.SetText(st.BadgeStyle.Colors.Japanese)
	sw.badgeColorLowEntry.SetText(st.BadgeStyle.Colors.Lowest)
	sw.badgeColorNewEntry.SetText(st.BadgeStyle.Colors.NewLow)
	sw.badgeColorCtrlEntry.SetText(st.BadgeStyle.Colors.Controller)
	sw.badgeColorVREntry.SetText(st.BadgeStyle.Colors.VR)
	sw.badgeColorEAEntry.SetText(st.BadgeStyle.Colors.EarlyAccess)
	sw.badgeColorCustomEntry.SetText(st.BadgeStyle.Colors.Custom)
	sw.badgeShowJPCheck.SetChecked(!st.BadgeStyle.Hidden.Japanese)
	sw.badgeShowLowCheck.SetChecked(!st.BadgeStyle.Hidden.Lowest)
	sw.badgeShowNewCheck.SetChecked(!st.BadgeStyle.Hidden.NewLow)
	sw.badgeShowCtrlCheck.SetChecked(!st.BadgeStyle.Hidden.Controller)
	sw.badgeShowVRCheck.SetChecked(!st.BadgeStyle.Hidden.VR)
	sw.badgeShowEACheck.SetChecked(!st.BadgeStyle.Hidden.EarlyAccess)
	sw.badgeShowCustomCheck.SetChecked(!st.BadgeStyle.Hidden.Custom)
	sw.refreshBadgeCheckLabels(st.BadgeStyle.Labels)
}

func (sw *showcaseWindow) applyStyleUIToActiveList() {
	l := sw.activeList()
	l.SheetTitle = strings.TrimSpace(sw.sheetTitleEntry.Text)
	st := l.Style

	st.Columns = parseIntDefault(strings.TrimSuffix(sw.columnsSelect.Selected, "列"), st.Columns)
	st.CardWidth = parseIntDefault(sw.cardWidthEntry.Text, st.CardWidth)
	st.CardHeight = parseIntDefault(sw.cardHeightEntry.Text, st.CardHeight)
	st.OuterPadding = parseIntDefault(sw.outerPadEntry.Text, st.OuterPadding)
	st.OuterBgColor = strings.TrimSpace(sw.outerBgEntry.Text())
	st.GridGapX = parseIntDefault(sw.gridGapXEntry.Text, st.GridGapX)
	st.GridGapY = parseIntDefault(sw.gridGapYEntry.Text, st.GridGapY)
	st.CardBgColor = strings.TrimSpace(sw.cardBgEntry.Text())
	st.CardRadius = parseIntDefault(sw.cardRadiusEntry.Text, st.CardRadius)
	st.CardShadow = sw.cardShadowCheck.Checked
	st.CardShadowBlur = parseIntDefault(sw.shadowBlurEntry.Text, st.CardShadowBlur)
	st.CardPadding = parseIntDefault(sw.cardPadEntry.Text, st.CardPadding)
	if strings.Contains(sw.overflowSelect.Selected, "インセット") {
		st.CornerOverflow = showcase.OverflowInset
	} else {
		st.CornerOverflow = showcase.OverflowClip
	}
	st.ThumbWidth = parseIntDefault(sw.thumbWidthEntry.Text, st.ThumbWidth)
	if strings.Contains(sw.thumbFitSelect.Selected, "縮小") {
		st.ThumbFit = showcase.ThumbFitWidth
	} else {
		st.ThumbFit = showcase.ThumbFitCover
	}
	st.ThumbTextGap = parseIntDefault(sw.thumbGapEntry.Text, st.ThumbTextGap)

	st.OrigPriceStyle = showcase.PriceStyle{
		DisplayMode: labelToPriceMode(sw.origModeSelect.Selected),
		BgColor:     strings.TrimSpace(sw.origBgEntry.Text()),
		TextColor:   strings.TrimSpace(sw.origFgEntry.Text()),
		Bold:        sw.origBoldCheck.Checked,
	}
	st.SalePriceStyle = showcase.PriceStyle{
		DisplayMode: labelToPriceMode(sw.saleModeSelect.Selected),
		BgColor:     strings.TrimSpace(sw.saleBgEntry.Text()),
		TextColor:   strings.TrimSpace(sw.saleFgEntry.Text()),
		Bold:        sw.saleBoldCheck.Checked,
	}

	st.HeaderStyle = readTextStyleControls(st.HeaderStyle, sw.hdrFontSelect, sw.hdrSizeEntry, sw.hdrLineEntry, sw.hdrColorEntry)
	st.TitleStyle = readTextStyleControls(st.TitleStyle, sw.titleFontSelect, sw.titleSizeEntry, sw.titleLineEntry, sw.titleColorEntry)
	st.HeadingStyle = readTextStyleControls(st.HeadingStyle, sw.headFontSelect, sw.headSizeEntry, sw.headLineEntry, sw.headColorEntry)
	st.BodyStyle = readTextStyleControls(st.BodyStyle, sw.bodyFontSelect, sw.bodySizeEntry, sw.bodyLineEntry, sw.bodyColorEntry)

	posV := showcase.BadgePosTop
	if sw.badgePosVSelect.Selected == "下部" {
		posV = showcase.BadgePosBottom
	}
	posH := showcase.BadgePosRight
	if sw.badgePosHSelect.Selected == "左側" {
		posH = showcase.BadgePosLeft
	}
	st.BadgeStyle = showcase.BadgeStyle{
		PosV:         posV,
		PosH:         posH,
		FontName:     sw.badgeFontSelect.Selected,
		FontSize:     parseFloatDefault(sw.badgeSizeEntry.Text, st.BadgeStyle.FontSize),
		CornerRadius: parseIntDefault(sw.badgeRadiusEntry.Text, st.BadgeStyle.CornerRadius),
		StartPadX:    parseIntDefault(sw.badgePadXEntry.Text, st.BadgeStyle.StartPadX),
		StartPadY:    parseIntDefault(sw.badgePadYEntry.Text, st.BadgeStyle.StartPadY),
		Gap:          parseIntDefault(sw.badgeGapEntry.Text, st.BadgeStyle.Gap),
		Labels: showcase.BadgeLabels{
			Japanese:    strings.TrimSpace(sw.badgeLabelJPEntry.Text),
			Lowest:      strings.TrimSpace(sw.badgeLabelLowEntry.Text),
			NewLow:      strings.TrimSpace(sw.badgeLabelNewEntry.Text),
			Controller:  strings.TrimSpace(sw.badgeLabelCtrlEntry.Text),
			VR:          strings.TrimSpace(sw.badgeLabelVREntry.Text),
			EarlyAccess: strings.TrimSpace(sw.badgeLabelEAEntry.Text),
		},
		Colors: showcase.BadgeColors{
			Japanese:    strings.TrimSpace(sw.badgeColorJPEntry.Text()),
			Lowest:      strings.TrimSpace(sw.badgeColorLowEntry.Text()),
			NewLow:      strings.TrimSpace(sw.badgeColorNewEntry.Text()),
			Controller:  strings.TrimSpace(sw.badgeColorCtrlEntry.Text()),
			VR:          strings.TrimSpace(sw.badgeColorVREntry.Text()),
			EarlyAccess: strings.TrimSpace(sw.badgeColorEAEntry.Text()),
			Custom:      strings.TrimSpace(sw.badgeColorCustomEntry.Text()),
		},
		Hidden: showcase.BadgeHidden{
			Japanese:    !sw.badgeShowJPCheck.Checked,
			Lowest:      !sw.badgeShowLowCheck.Checked,
			NewLow:      !sw.badgeShowNewCheck.Checked,
			Controller:  !sw.badgeShowCtrlCheck.Checked,
			VR:          !sw.badgeShowVRCheck.Checked,
			EarlyAccess: !sw.badgeShowEACheck.Checked,
			Custom:      !sw.badgeShowCustomCheck.Checked,
		},
	}

	st.Normalize()
	l.Style = st
	sw.refreshBadgeCheckLabels(st.BadgeStyle.Labels)
}

func (sw *showcaseWindow) refreshBadgeCheckLabels(labels showcase.BadgeLabels) {
	pairs := map[string]string{
		"日本語対応":    labels.Japanese,
		"最安値":      labels.Lowest,
		"最安更新":     labels.NewLow,
		"コントローラー対応": labels.Controller,
		"VR対応":     labels.VR,
		"早期アクセス":   labels.EarlyAccess,
	}
	for key, custom := range pairs {
		chk, ok := sw.itemBadgeChecks[key]
		if !ok || chk == nil {
			continue
		}
		if custom != "" && custom != key {
			chk.Text = fmt.Sprintf("%s (%s)", custom, key)
		} else {
			chk.Text = key
		}
		chk.Refresh()
	}
}

func (sw *showcaseWindow) applyAllUIToActiveList() {
	sw.applyItemEditsAndPreview()
	sw.applyStyleUIToActiveList()
}

func (sw *showcaseWindow) scheduleRender() {
	l := sw.activeList()
	useSample := sw.sampleCheck.Checked || len(l.Items) == 0

	var items []showcase.ListItem
	if useSample {
		items = showcase.SampleItems()
	} else {
		items = make([]showcase.ListItem, len(l.Items))
		copy(items, l.Items)
	}
	title := l.DisplaySheetTitle()
	style := l.Style
	style.Normalize()

	// Trigger async downloads for any uncached thumbnail URLs; when they finish, re-render automatically.
	for _, it := range items {
		if it.ThumbURL != "" {
			_ = sw.owner.getOrLoadImage(it.ThumbURL)
		}
	}

	sw.renderMu.Lock()
	sw.renderSeq++
	seq := sw.renderSeq
	sw.renderMu.Unlock()

	go func() {
		img := showcase.RenderSheet(title, items, style, func(it showcase.ListItem) image.Image {
			if it.ThumbURL == "" {
				return nil
			}
			sw.owner.imgMu.RLock()
			cached := sw.owner.imgCache[it.ThumbURL]
			sw.owner.imgMu.RUnlock()
			return cached
		})

		sw.renderMu.Lock()
		if seq != sw.renderSeq {
			sw.renderMu.Unlock()
			return
		}
		sw.renderedImg = img
		sw.renderMu.Unlock()

		b := img.Bounds()
		cols := style.Columns
		rows := (len(items) + cols - 1) / cols
		sampleTag := ""
		if useSample {
			sampleTag = " [サンプル]"
		}

		fyne.Do(func() {
			sw.previewImg.Image = img
			sw.previewImg.Refresh()
			sw.sizeInfoLabel.SetText(fmt.Sprintf("画像サイズ: %d × %d px (%d列 × %d行 / %d件)%s",
				b.Dx(), b.Dy(), cols, rows, len(items), sampleTag))
		})
	}()
}

func (sw *showcaseWindow) exportPNG() {
	sw.applyAllUIToActiveList()
	sw.saveStore()

	l := sw.activeList()
	title := l.DisplaySheetTitle()
	style := l.Style
	style.Normalize()

	useSample := sw.sampleCheck.Checked || len(l.Items) == 0
	var items []showcase.ListItem
	if useSample {
		items = showcase.SampleItems()
	} else {
		items = make([]showcase.ListItem, len(l.Items))
		copy(items, l.Items)
	}

	safeName := sanitizeFileName(l.Name)
	if safeName == "" {
		safeName = "steam-sale-list"
	}

	showNativeSavePNGDialog(sw.win, safeName+".png", func(chosenPath string) {
		sw.exportPNGBtn.Disable()
		sw.exportProgress.SetValue(0.05)
		sw.exportStatus.SetText("PNG 出力を開始しています...")
		sw.exportBox.Show()
		sw.statusLabel.SetText("PNG 出力中...")

		go func() {
			img := showcase.RenderSheetWithProgress(title, items, style, func(it showcase.ListItem) image.Image {
				if it.ThumbURL == "" {
					return nil
				}
				sw.owner.imgMu.RLock()
				cached := sw.owner.imgCache[it.ThumbURL]
				sw.owner.imgMu.RUnlock()
				return cached
			}, func(ratio float64, stage string) {
				v := 0.05 + ratio*0.65
				fyne.Do(func() {
					sw.exportProgress.SetValue(v)
					sw.exportStatus.SetText(stage)
				})
			})

			err := showcase.SavePNGWithProgress(chosenPath, img, func(ratio float64, stage string) {
				v := 0.70 + ratio*0.30
				fyne.Do(func() {
					sw.exportProgress.SetValue(v)
					sw.exportStatus.SetText(stage)
				})
			})

			fyne.Do(func() {
				sw.exportPNGBtn.Enable()
				if err != nil {
					sw.exportBox.Hide()
					sw.statusLabel.SetText("PNG 保存エラー: " + err.Error())
					dialog.ShowError(err, sw.win)
					return
				}
				b := img.Bounds()
				sw.renderMu.Lock()
				sw.renderedImg = img
				sw.renderMu.Unlock()
				sw.previewImg.Image = img
				sw.previewImg.Refresh()

				sw.exportProgress.SetValue(1.0)
				sw.exportStatus.SetText(fmt.Sprintf("完了 (%d×%d px)", b.Dx(), b.Dy()))
				sw.statusLabel.SetText(fmt.Sprintf("PNGを保存しました (%d×%d px): %s", b.Dx(), b.Dy(), filepath.Base(chosenPath)))
				go func() {
					time.Sleep(2 * time.Second)
					fyne.Do(func() {
						if !sw.exportPNGBtn.Disabled() {
							sw.exportBox.Hide()
						}
					})
				}()
			})
		}()
	})
}

func (sw *showcaseWindow) promptRefreshListPrices() {
	l := sw.activeList()
	targetCount := 0
	for _, it := range l.Items {
		if it.AppID > 0 {
			targetCount++
		}
	}
	if targetCount == 0 {
		dialog.ShowInformation("更新対象がありません", "このリストに Steam ゲームが登録されていません。メイン画面からゲームを追加してから実行してください。", sw.win)
		return
	}

	msg := widget.NewLabel(fmt.Sprintf(
		"リスト「%s」（%d件）の元価格・新価格・割引率を Steam の最新価格で上書き更新します。\n※ 見出し・本文・主要タグ・並び順は変更されません。",
		l.Name, targetCount,
	))
	msg.Wrapping = fyne.TextWrapBreak

	updateBadgesCheck := widget.NewCheck("バッジも更新する (最安値 / 最安更新 / コントローラー / VR / 早期アクセス)", nil)
	updateBadgesCheck.SetChecked(true)

	body := container.NewVBox(msg, updateBadgesCheck)
	d := dialog.NewCustomConfirm("価格を最新情報に更新", "更新する", "キャンセル", body, func(confirmed bool) {
		if !confirmed {
			return
		}
		sw.applyAllUIToActiveList()
		sw.refreshListPrices(updateBadgesCheck.Checked)
	}, sw.win)
	d.Resize(fyne.NewSize(500, 210))
	d.Show()
}

func (sw *showcaseWindow) refreshListPrices(updateBadges bool) {
	l := sw.activeList()
	listID := l.ID
	seen := make(map[int]bool, len(l.Items))
	appIDs := make([]int, 0, len(l.Items))
	for _, it := range l.Items {
		if it.AppID > 0 && !seen[it.AppID] {
			seen[it.AppID] = true
			appIDs = append(appIDs, it.AppID)
		}
	}
	if len(appIDs) == 0 {
		return
	}

	sw.refreshPriceBtn.Disable()
	sw.exportProgress.SetValue(0.1)
	sw.exportStatus.SetText(fmt.Sprintf("最新価格を取得中 (%dタイトル)...", len(appIDs)))
	sw.exportBox.Show()
	sw.statusLabel.SetText("Steam から最新価格を取得中...")

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
		defer cancel()

		latestItems, err := sw.owner.steamCli.FetchStoreItems(ctx, appIDs, sw.owner.cfg.APIKey, true)
		if err != nil {
			fyne.Do(func() {
				sw.refreshPriceBtn.Enable()
				sw.exportBox.Hide()
				sw.statusLabel.SetText("価格更新エラー: " + err.Error())
				dialog.ShowError(err, sw.win)
			})
			return
		}

		byID := make(map[int]steam.GameItem, len(latestItems))
		for _, g := range latestItems {
			byID[g.AppID] = g
		}

		var histMap map[int]*steam.PriceHistory
		if updateBadges {
			fyne.Do(func() {
				sw.exportProgress.SetValue(0.6)
				sw.exportStatus.SetText("過去最安値バッジを更新中...")
			})
			histMap, _ = sw.owner.steamCli.FetchPriceHistory(ctx, appIDs)
		}

		fyne.Do(func() {
			sw.refreshPriceBtn.Enable()
			sw.exportProgress.SetValue(1.0)
			sw.exportBox.Hide()

			// Find the target list in case user switched lists during fetch.
			var target *showcase.NamedList
			for _, candidate := range sw.owner.listStore.Lists {
				if candidate != nil && candidate.ID == listID {
					target = candidate
					break
				}
			}
			if target == nil {
				return
			}

			updatedCnt, onSaleCnt, regularCnt := 0, 0, 0
			for i := range target.Items {
				g, ok := byID[target.Items[i].AppID]
				if !ok {
					continue
				}
				var hist *steam.PriceHistory
				if histMap != nil {
					hist = histMap[g.AppID]
				}
				det, _ := sw.owner.steamCli.CachedAppDetails(g.AppID)
				applyRefreshedPriceAndBadges(&target.Items[i], g, hist, det, updateBadges)
				updatedCnt++
				if g.DiscountPercent > 0 {
					onSaleCnt++
				} else {
					regularCnt++
				}
			}

			target.UpdatedAt = time.Now()
			_ = showcase.SaveStore(sw.owner.listsPath, sw.owner.listStore)

			if sw.activeList().ID == target.ID {
				sw.itemsList.Refresh()
				sw.loadActiveItemToUI()
				sw.scheduleRender()
			}
			badgeNote := ""
			if updateBadges {
				badgeNote = "・バッジ更新済"
			}
			sw.statusLabel.SetText(fmt.Sprintf("最新価格へ更新完了 (%d件: セール中 %d件 / 定価 %d件%s)", updatedCnt, onSaleCnt, regularCnt, badgeNote))
		})
	}()
}

func applyRefreshedPriceAndBadges(item *showcase.ListItem, latest steam.GameItem, hist *steam.PriceHistory, det *steam.AppDetails, updateBadges bool) {
	item.DiscountPercent = latest.DiscountPercent
	if latest.DiscountPercent > 0 {
		item.OriginalPrice = latest.FormattedOriginal
		item.SalePrice = latest.FormattedFinal
	} else {
		item.OriginalPrice = ""
		item.SalePrice = latest.FormattedFinal
	}

	if !updateBadges {
		return
	}

	// Preserve existing Japanese badge (if appdetails wasn't fetched) and any user custom badges.
	presetSet := make(map[string]bool, len(presetStatusBadges))
	for _, p := range presetStatusBadges {
		presetSet[p] = true
	}
	hadJapanese := false
	var customBadges []string
	for _, b := range item.Badges {
		b = strings.TrimSpace(b)
		if b == "" {
			continue
		}
		if b == "日本語対応" {
			hadJapanese = true
		}
		if !presetSet[b] {
			customBadges = append(customBadges, b)
		}
	}

	var nextBadges []string
	if (det != nil && det.SupportsJapanese) || (det == nil && hadJapanese) {
		nextBadges = append(nextBadges, "日本語対応")
	}
	if hist != nil && hist.HasData {
		switch hist.CompareCurrent(latest.FinalPriceCents, latest.DiscountPercent) {
		case steam.LowStatusNewRecord:
			nextBadges = append(nextBadges, "最安更新")
		case steam.LowStatusMatch:
			nextBadges = append(nextBadges, "最安値")
		}
	}
	if latest.ControllerSupported {
		nextBadges = append(nextBadges, "コントローラー対応")
	}
	if latest.VRSupported {
		nextBadges = append(nextBadges, "VR対応")
	}
	if containsInt(latest.TagIDs, 493) {
		nextBadges = append(nextBadges, "早期アクセス")
	}
	nextBadges = append(nextBadges, customBadges...)
	item.Badges = nextBadges
}

func (sw *showcaseWindow) promptNewList() {
	entry := newIMEEntry(sw.win)
	entry.SetPlaceHolder("例: 2026・Steamオータムセール")
	d := dialog.NewForm("新しいリストを作成", "作成", "キャンセル", []*widget.FormItem{
		widget.NewFormItem("リスト名", entry),
	}, func(ok bool) {
		if !ok {
			return
		}
		name := strings.TrimSpace(entry.Text)
		if name == "" {
			name = fmt.Sprintf("リスト %d", len(sw.owner.listStore.Lists)+1)
		}
		nl := showcase.NewNamedList(name)
		sw.owner.listStore.Lists = append(sw.owner.listStore.Lists, nl)
		sw.activeListIdx = len(sw.owner.listStore.Lists) - 1
		sw.activeItemIdx = -1
		sw.saveStore()
		sw.syncListSelector()
		sw.loadActiveListToUI()
	}, sw.win)
	d.Resize(fyne.NewSize(420, 170))
	d.Show()
}

func (sw *showcaseWindow) promptRenameList() {
	l := sw.activeList()
	entry := newIMEEntry(sw.win)
	entry.SetText(l.Name)
	d := dialog.NewForm("リスト名を変更", "変更", "キャンセル", []*widget.FormItem{
		widget.NewFormItem("新しいリスト名", entry),
	}, func(ok bool) {
		if !ok {
			return
		}
		name := strings.TrimSpace(entry.Text)
		if name == "" {
			return
		}
		if l.SheetTitle == l.Name {
			l.SheetTitle = name
		}
		l.Name = name
		sw.saveStore()
		sw.syncListSelector()
		sw.loadActiveListToUI()
	}, sw.win)
	d.Resize(fyne.NewSize(420, 170))
	d.Show()
}

func (sw *showcaseWindow) duplicateActiveList() {
	src := sw.activeList()
	cp := showcase.NewNamedList(src.Name + " (コピー)")
	cp.SheetTitle = src.SheetTitle
	cp.AllowDuplicates = src.AllowDuplicates
	cp.Style = src.Style
	cp.Items = make([]showcase.ListItem, len(src.Items))
	copy(cp.Items, src.Items)
	sw.owner.listStore.Lists = append(sw.owner.listStore.Lists, cp)
	sw.activeListIdx = len(sw.owner.listStore.Lists) - 1
	sw.activeItemIdx = -1
	sw.saveStore()
	sw.syncListSelector()
	sw.loadActiveListToUI()
}

func (sw *showcaseWindow) deleteActiveList() {
	if len(sw.owner.listStore.Lists) <= 1 {
		dialog.ShowInformation("削除できません", "最後の1件は削除できません。内容をクリアするか新規作成してから削除してください。", sw.win)
		return
	}
	name := sw.activeList().Name
	dialog.ShowConfirm("リストを削除", fmt.Sprintf("リスト「%s」を削除しますか？", name), func(ok bool) {
		if !ok {
			return
		}
		idx := sw.activeListIdx
		sw.owner.listStore.Lists = append(sw.owner.listStore.Lists[:idx], sw.owner.listStore.Lists[idx+1:]...)
		if sw.activeListIdx >= len(sw.owner.listStore.Lists) {
			sw.activeListIdx = len(sw.owner.listStore.Lists) - 1
		}
		sw.activeItemIdx = -1
		sw.saveStore()
		sw.syncListSelector()
		sw.loadActiveListToUI()
	}, sw.win)
}

func (sw *showcaseWindow) moveActiveItem(delta int) {
	l := sw.activeList()
	i := sw.activeItemIdx
	j := i + delta
	if i < 0 || i >= len(l.Items) || j < 0 || j >= len(l.Items) {
		return
	}
	l.Items[i], l.Items[j] = l.Items[j], l.Items[i]
	sw.activeItemIdx = j
	sw.itemsList.Refresh()
	sw.itemsList.Select(j)
	sw.saveStore()
	sw.scheduleRender()
}

func (sw *showcaseWindow) removeActiveItem() {
	l := sw.activeList()
	i := sw.activeItemIdx
	if i < 0 || i >= len(l.Items) {
		return
	}
	l.Items = append(l.Items[:i], l.Items[i+1:]...)
	if sw.activeItemIdx >= len(l.Items) {
		sw.activeItemIdx = len(l.Items) - 1
	}
	sw.saveStore()
	sw.loadActiveListToUI()
}

func newNumEntry(w fyne.Window, onChange func()) *imeEntry {
	e := newASCIIEntry(w)
	e.OnChanged = func(_ string) { onChange() }
	return e
}

func newHexEntry(w fyne.Window, defaultHex string, onChange func()) *colorHexField {
	return newColorHexField(w, defaultHex, onChange)
}

func labeledField(label string, obj fyne.CanvasObject) fyne.CanvasObject {
	return container.NewVBox(widget.NewLabel(label), obj)
}

func newTextStyleControls(w fyne.Window, fontOptions []string, defaultColor string, onChange func()) (*widget.Select, *imeEntry, *imeEntry, *colorHexField) {
	fs := widget.NewSelect(fontOptions, func(_ string) { onChange() })
	sz := newNumEntry(w, onChange)
	lh := newNumEntry(w, onChange)
	col := newHexEntry(w, defaultColor, onChange)
	return fs, sz, lh, col
}

func buildTextStyleSection(title string, fs *widget.Select, sz, lh *imeEntry, col *colorHexField) fyne.CanvasObject {
	return container.NewVBox(
		widget.NewLabelWithStyle(title+" の文字スタイル", fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewGridWithColumns(2,
			labeledField("フォント:", fs),
			labeledField("文字色 (HEX):", col.Object()),
		),
		container.NewGridWithColumns(2,
			labeledField("フォントサイズ (px):", sz),
			labeledField("行の高さ (px):", lh),
		),
	)
}

func setTextStyleControls(ts showcase.TextStyle, fs *widget.Select, sz, lh *imeEntry, col *colorHexField) {
	selectOrFirst(fs, ts.FontName)
	sz.SetText(formatFloat(ts.FontSize))
	lh.SetText(formatFloat(ts.LineHeight))
	col.SetText(ts.Color)
}

func readTextStyleControls(cur showcase.TextStyle, fs *widget.Select, sz, lh *imeEntry, col *colorHexField) showcase.TextStyle {
	return showcase.TextStyle{
		FontName:   fs.Selected,
		FontSize:   parseFloatDefault(sz.Text, cur.FontSize),
		LineHeight: parseFloatDefault(lh.Text, cur.LineHeight),
		Color:      strings.TrimSpace(col.Text()),
	}
}

func selectOrFirst(sel *widget.Select, want string) {
	for _, opt := range sel.Options {
		if opt == want {
			sel.SetSelected(opt)
			return
		}
	}
	if len(sel.Options) > 0 {
		sel.SetSelected(sel.Options[0])
	}
}

func priceModeToLabel(m string) string {
	switch m {
	case showcase.PriceModeSlash:
		return "斜線"
	case showcase.PriceModeStrike:
		return "取り消し線"
	default:
		return "そのまま"
	}
}

func labelToPriceMode(lbl string) string {
	switch lbl {
	case "斜線":
		return showcase.PriceModeSlash
	case "取り消し線":
		return showcase.PriceModeStrike
	default:
		return showcase.PriceModePlain
	}
}

func parseIntDefault(s string, fallback int) int {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return fallback
	}
	return v
}

func parseFloatDefault(s string, fallback float64) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func formatFloat(v float64) string {
	if v == float64(int(v)) {
		return strconv.Itoa(int(v))
	}
	return fmt.Sprintf("%.1f", v)
}

func sanitizeFileName(name string) string {
	replacer := strings.NewReplacer(
		"\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_",
	)
	return strings.TrimSpace(replacer.Replace(name))
}
