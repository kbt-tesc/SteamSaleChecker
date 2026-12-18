package ui

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	_ "image/jpeg"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"steam-sale-checker/internal/steam"
)

//go:embed assets/nms_header.jpg
var embeddedNMSHeaderJPEG []byte

var (
	nmsHeaderOnce sync.Once
	nmsHeaderImg  image.Image
)

// Static snapshot taken from https://store.steampowered.com/app/275850/No_Mans_Sky/?l=japanese
const (
	nmsAppID            = 275850
	nmsStoreURL         = "https://store.steampowered.com/app/275850/No_Mans_Sky/?l=japanese"
	nmsTitle            = "No Man's Sky"
	nmsDeveloper        = "Hello Games"
	nmsDiscountLabel    = "-60%"
	nmsOriginalPrice    = "¥ 6,500"
	nmsFinalPrice       = "¥ 2,600"
	nmsShortDescription = "『No Man's Sky』は自動生成される無限の宇宙を舞台とする、探索と生存をテーマとしたSFゲームです。"
)

var nmsAboutBlocks = []steam.DescBlock{
	{
		Kind: steam.DescBlockQuote,
		Text: nmsShortDescription,
	},
	{
		Kind: steam.DescBlockText,
		Text: "古典的なSFの冒険と想像力から着想を得た『No Man's Sky』で、プレイヤーはユニークな惑星と生命体、そして危険とアクションに満ちた銀河を探索します。",
	},
	{
		Kind: steam.DescBlockText,
		Text: "『No Man's Sky』には遥か彼方にある数々の恒星が登場し、それぞれが生命を持つ複数の惑星を持っています。プレイヤーは好きな惑星を選んで探索します。深宇宙から惑星の表面までスムーズに飛びましょう。そこにはローディング画面も制限もありません。この無限に自動生成される宇宙において、プレイヤーはまだ誰も見たことがない様々な場所と生き物を発見することになります。もしかすると、その先それらを誰も発見することはないかもしれません。",
	},
	{
		Kind: steam.DescBlockHeading,
		Text: "壮大な宇宙旅行に出発",
	},
	{
		Kind: steam.DescBlockText,
		Text: "銀河の中心には好奇心を掻き立てる、魅力的な鼓動が刻まれています。そこに向かって旅立ち、宇宙の真の姿を知りましょう。しかし、攻撃的な生き物や狂暴な宇宙海賊など、宇宙は危険に溢れた場所でもあります。生存するためには適切な選択、そして宇宙船、武器、スーツのアップグレードが必要となります。",
	},
	{
		Kind: steam.DescBlockHeading,
		Text: "自分で運命を決定",
	},
	{
		Kind: steam.DescBlockText,
		Text: "『No Man's Sky』は自由度が高く、行動はプレイヤー次第です。戦士となって敵を倒して略奪し、海賊を撃破して財宝を手に入れますか？宇宙船をアップグレードすることで速度と武器が強化され、さらなる力が得られます。",
	},
	{
		Kind: steam.DescBlockText,
		Text: "交易商人となるのもいいでしょう。忘れ去られた世界で豊かな資源を獲得し、高い価格で販売しましょう。貨物スペースに投資して、さらなる利益を獲得できます。",
	},
	{
		Kind: steam.DescBlockText,
		Text: "それとも探検者となりますか？既知の宇宙を飛び出して、まだ誰も見たことがない場所や物を発見しましょう。エンジンをアップグレードしてさらに遠くまでジャンプし、スーツを強化して死をもたらすような有害な環境でも活動できるようにすることが可能です。",
	},
	{
		Kind: steam.DescBlockHeading,
		Text: "壮大な旅を共有",
	},
	{
		Kind: steam.DescBlockText,
		Text: "銀河は生命の息づく場所です。交易戦団が恒星と恒星の間を飛び、様々な勢力が領地を広げ、海賊が略奪を行い、警察は監視を行っています。他の全てのプレイヤーも同じ銀河に住んでおり、既知の外に広がる宇宙のマップで発見物を共有できます。他のプレイヤーの行動が自分に影響を与えることもあるかもしれません…",
	},
}

func loadEmbeddedNMSHeader() image.Image {
	nmsHeaderOnce.Do(func() {
		if len(embeddedNMSHeaderJPEG) > 0 {
			if im, _, err := image.Decode(bytes.NewReader(embeddedNMSHeaderJPEG)); err == nil && im != nil {
				nmsHeaderImg = im
				return
			}
		}
		nmsHeaderImg = makePlaceholderImage(230, 107)
	})
	return nmsHeaderImg
}

// nmsFooterBanner renders a permanent, non-dismissible No Man's Sky footer banner
// anchored to the bottom of every application window on the joke branch.
type nmsFooterBanner struct {
	isDarkFn   func() bool
	root       fyne.CanvasObject
	bg         *canvas.Rectangle
	accentBar  *canvas.Rectangle
	thumb      *tappableThumb
	promoBadge *badgeBox
	titleTxt   *canvas.Text
	devTxt     *canvas.Text
	discountBx *badgeBox
	origPrice  *strikePrice
	arrowTxt   *canvas.Text
	finalPrice *canvas.Text
	descCard   *cardSurface
	descWidget *jpRichDesc
	descScroll *fastVScroll
	storeBtn   *widget.Button
}

func newNMSFooterBanner(isDarkFn func() bool, openURL func(string)) *nmsFooterBanner {
	b := &nmsFooterBanner{
		isDarkFn: isDarkFn,
	}

	openStore := func() {
		if openURL != nil {
			openURL(nmsStoreURL)
		}
	}

	b.accentBar = canvas.NewRectangle(color.NRGBA{R: 217, G: 72, B: 59, A: 255})
	b.accentBar.SetMinSize(fyne.NewSize(0, 2))

	b.bg = canvas.NewRectangle(color.NRGBA{R: 15, G: 22, B: 31, A: 255})

	// Embedded official Steam header thumbnail (460x215 aspect ratio -> 236x110).
	b.thumb = newTappableThumb(loadEmbeddedNMSHeader(), fyne.NewSize(236, 110), false, openStore)
	b.thumb.SetActive(true)

	b.promoBadge = newBadgeBox(
		"★ 固定バナー",
		10.5,
		color.NRGBA{R: 198, G: 54, B: 54, A: 255},
		badgeWhiteFg,
		0,
	)

	b.titleTxt = canvas.NewText(nmsTitle, color.NRGBA{R: 242, G: 248, B: 255, A: 255})
	b.titleTxt.TextSize = 16
	b.titleTxt.TextStyle = fyne.TextStyle{Bold: true}

	b.devTxt = canvas.NewText("開発: "+nmsDeveloper, color.NRGBA{R: 158, G: 176, B: 196, A: 255})
	b.devTxt.TextSize = 12

	b.discountBx = newBadgeBox(nmsDiscountLabel, 12, steamDiscountBg, steamDiscountFg, 48)
	b.origPrice = newStrikePrice(12, color.NRGBA{R: 152, G: 168, B: 184, A: 255})
	b.arrowTxt = canvas.NewText("→", color.NRGBA{R: 152, G: 168, B: 184, A: 255})
	b.arrowTxt.TextSize = 12
	b.finalPrice = canvas.NewText(nmsFinalPrice, color.NRGBA{R: 118, G: 214, B: 255, A: 255})
	b.finalPrice.TextSize = 15
	b.finalPrice.TextStyle = fyne.TextStyle{Bold: true}

	b.storeBtn = widget.NewButtonWithIcon("Steam ストアで見る", theme.ComputerIcon(), openStore)
	b.storeBtn.Importance = widget.HighImportance

	headerLeft := container.NewHBox(
		container.NewCenter(b.promoBadge.root),
		container.NewCenter(b.titleTxt),
		container.NewCenter(b.devTxt),
	)

	headerRight := container.NewHBox(
		container.NewCenter(b.discountBx.root),
		container.NewCenter(b.origPrice.root),
		container.NewCenter(b.arrowTxt),
		container.NewCenter(b.finalPrice),
		container.NewCenter(b.storeBtn),
	)

	headerRow := container.NewBorder(nil, nil, headerLeft, headerRight)

	b.descWidget = newJPRichDesc(isDarkFn)
	b.descWidget.SetBlocks(nmsAboutBlocks)

	descPadded := container.New(layout.NewCustomPaddedLayout(2, 4, 4, 8), b.descWidget)
	b.descScroll = newFastVScroll(descPadded, wheelScrollMultiplier)
	b.descScroll.SetMinSize(fyne.NewSize(280, 74))

	b.descCard = newCardSurface(
		b.descScroll,
		color.NRGBA{R: 22, G: 31, B: 42, A: 255},
		color.NRGBA{R: 46, G: 66, B: 88, A: 255},
		4, 6,
	)

	rightBody := container.NewBorder(headerRow, nil, nil, nil, b.descCard.root)
	thumbWrap := container.NewCenter(b.thumb)
	inner := container.NewBorder(nil, nil, thumbWrap, nil, rightBody)
	paddedInner := container.New(layout.NewCustomPaddedLayout(7, 8, 12, 12), inner)

	bodyStack := container.NewStack(b.bg, paddedInner)
	b.root = container.NewBorder(b.accentBar, nil, nil, nil, bodyStack)

	b.RefreshTheme()
	return b
}

// Root returns the canvas object to attach to the bottom slot of a window Border layout.
func (b *nmsFooterBanner) Root() fyne.CanvasObject {
	return b.root
}

// RefreshTheme updates the banner's colors to match the current Dark/Light theme.
func (b *nmsFooterBanner) RefreshTheme() {
	dark := b.isDarkFn == nil || b.isDarkFn()

	if dark {
		b.bg.FillColor = color.NRGBA{R: 15, G: 22, B: 31, A: 255}
		b.titleTxt.Color = color.NRGBA{R: 242, G: 248, B: 255, A: 255}
		b.devTxt.Color = color.NRGBA{R: 158, G: 176, B: 196, A: 255}
		muted := color.NRGBA{R: 152, G: 168, B: 184, A: 255}
		b.origPrice.Set(nmsOriginalPrice, muted)
		b.arrowTxt.Color = muted
		b.finalPrice.Color = color.NRGBA{R: 118, G: 214, B: 255, A: 255}
		b.descCard.SetColors(
			color.NRGBA{R: 22, G: 31, B: 42, A: 255},
			color.NRGBA{R: 46, G: 66, B: 88, A: 255},
		)
	} else {
		b.bg.FillColor = color.NRGBA{R: 230, G: 238, B: 247, A: 255}
		b.titleTxt.Color = color.NRGBA{R: 20, G: 32, B: 46, A: 255}
		b.devTxt.Color = color.NRGBA{R: 82, G: 98, B: 116, A: 255}
		muted := color.NRGBA{R: 100, G: 112, B: 126, A: 255}
		b.origPrice.Set(nmsOriginalPrice, muted)
		b.arrowTxt.Color = muted
		b.finalPrice.Color = color.NRGBA{R: 0, G: 96, B: 176, A: 255}
		b.descCard.SetColors(
			color.NRGBA{R: 250, G: 252, B: 255, A: 255},
			color.NRGBA{R: 198, G: 212, B: 228, A: 255},
		)
	}

	b.bg.Refresh()
	b.titleTxt.Refresh()
	b.devTxt.Refresh()
	b.arrowTxt.Refresh()
	b.finalPrice.Refresh()
	b.descWidget.Refresh()
}
