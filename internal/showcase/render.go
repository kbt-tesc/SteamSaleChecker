package showcase

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// ThumbLookup resolves an optional decoded thumbnail image for a given URL or AppID.
type ThumbLookup func(item ListItem) image.Image

// opentype.Face reuses an internal rasterizer buffer and is not safe for concurrent draws.
var renderMu sync.Mutex

// ProgressFunc reports rendering/saving progress (0.0 to 1.0) and a short Japanese status label.
type ProgressFunc func(ratio float64, stage string)

// RenderSheet renders a complete showcase sheet into a crisp anti-aliased RGBA image.
func RenderSheet(title string, items []ListItem, style SheetStyle, lookup ThumbLookup) *image.RGBA {
	return RenderSheetWithProgress(title, items, style, lookup, nil)
}

// RenderSheetWithProgress renders a showcase sheet while periodically reporting per-card progress.
func RenderSheetWithProgress(title string, items []ListItem, style SheetStyle, lookup ThumbLookup, onProgress ProgressFunc) *image.RGBA {
	renderMu.Lock()
	defer renderMu.Unlock()

	style.Normalize()

	cols := style.Columns
	if len(items) == 0 {
		items = SampleItems()
	}
	rows := (len(items) + cols - 1) / cols
	if rows < 1 {
		rows = 1
	}

	title = strings.TrimSpace(title)
	headerH := 0
	if title != "" {
		headerH = int(math.Ceil(style.HeaderStyle.LineHeight)) + 16
	}

	pad := style.OuterPadding
	canvasW := pad*2 + cols*style.CardWidth + (cols-1)*style.GridGapX
	canvasH := pad*2 + headerH + rows*style.CardHeight + (rows-1)*style.GridGapY
	if canvasW < 320 {
		canvasW = 320
	}
	if canvasH < 180 {
		canvasH = 180
	}

	dst := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
	outerBg := parseHexColor(style.OuterBgColor, color.NRGBA{R: 11, G: 18, B: 25, A: 255})
	draw.Draw(dst, dst.Bounds(), &image.Uniform{C: outerBg}, image.Point{}, draw.Src)

	// Draw sheet header title
	if title != "" {
		hdrFace := ResolveFontFace(style.HeaderStyle.FontName, style.HeaderStyle.FontSize)
		hdrCol := parseHexColor(style.HeaderStyle.Color, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		shadowCol := color.NRGBA{R: 0, G: 0, B: 0, A: 185}
		ascent := hdrFace.Metrics().Ascent.Ceil()
		baseY := pad + ascent + 2
		drawTextLine(dst, hdrFace, title, pad+2, baseY+2, shadowCol, true, canvasW-pad*2)
		drawTextLine(dst, hdrFace, title, pad, baseY, hdrCol, true, canvasW-pad*2)
	}

	gridTop := pad + headerH
	totalCards := len(items)
	for i, item := range items {
		if onProgress != nil {
			onProgress(float64(i)/float64(maxInt(1, totalCards)), fmt.Sprintf("カード描画中 (%d / %d)...", i+1, totalCards))
		}
		r := i / cols
		c := i % cols
		x := pad + c*(style.CardWidth+style.GridGapX)
		y := gridTop + r*(style.CardHeight+style.GridGapY)

		if style.CardShadow && style.CardShadowBlur > 0 {
			drawRoundedShadow(dst, image.Rect(x, y, x+style.CardWidth, y+style.CardHeight), style.CardRadius, style.CardShadowBlur)
		}

		cardImg := renderCard(item, style, lookup)
		compositeRoundedCard(dst, cardImg, x, y, style.CardRadius)
	}
	if onProgress != nil {
		onProgress(1.0, fmt.Sprintf("カード描画完了 (%d件)", totalCards))
	}

	return dst
}

// SavePNG writes img to disk as a lossless PNG file.
func SavePNG(path string, img image.Image) error {
	return SavePNGWithProgress(path, img, nil)
}

// SavePNGWithProgress writes img to disk as a PNG file while reporting encoding progress.
func SavePNGWithProgress(path string, img image.Image, onProgress ProgressFunc) error {
	if onProgress != nil {
		onProgress(0.1, "PNG ファイル作成中...")
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()

	if onProgress != nil {
		onProgress(0.35, "PNG エンコード・書き込み中...")
	}
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(f, img); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if onProgress != nil {
		onProgress(1.0, "PNG 保存完了")
	}
	return nil
}

func renderCard(item ListItem, st SheetStyle, lookup ThumbLookup) *image.RGBA {
	w, h := st.CardWidth, st.CardHeight
	card := image.NewRGBA(image.Rect(0, 0, w, h))

	cardBg := parseHexColor(st.CardBgColor, color.NRGBA{R: 21, G: 32, B: 43, A: 255})
	draw.Draw(card, card.Bounds(), &image.Uniform{C: cardBg}, image.Point{}, draw.Src)

	// Corner overflow handling:
	// - "clip": content may reach outer padding and is cleanly clipped by the rounded card mask.
	// - "inset": guarantee enough inner inset so content never hits rounded corners.
	innerPad := st.CardPadding
	if st.CornerOverflow == OverflowInset && st.CardRadius > 0 {
		minInset := int(math.Ceil(float64(st.CardRadius) * 0.45))
		if minInset < 4 {
			minInset = 4
		}
		if innerPad < minInset {
			innerPad = minInset
		}
	}

	inX := innerPad
	inY := innerPad
	inW := w - innerPad*2
	inH := h - innerPad*2
	if inW < 100 {
		inW = 100
	}
	if inH < 60 {
		inH = 60
	}

	// Left Thumbnail
	thumbW := st.ThumbWidth
	if thumbW > inW/2 {
		thumbW = inW / 2
	}
	thumbRect := image.Rect(inX, inY, inX+thumbW, inY+inH)
	var thumbImg image.Image
	if lookup != nil {
		thumbImg = lookup(item)
	}
	if thumbImg != nil {
		if st.ThumbFit == ThumbFitWidth {
			drawImageFitWidth(card, thumbRect, thumbImg)
		} else {
			drawImageCover(card, thumbRect, thumbImg)
		}
	} else {
		if st.ThumbFit == ThumbFitWidth {
			// Steam header standard aspect ratio (~460x215 = 2.14:1)
			fitH := int(math.Round(float64(thumbRect.Dx()) * 215.0 / 460.0))
			if fitH > thumbRect.Dy() {
				fitH = thumbRect.Dy()
			}
			y0 := thumbRect.Min.Y + (thumbRect.Dy()-fitH)/2
			drawSampleThumbArtwork(card, image.Rect(thumbRect.Min.X, y0, thumbRect.Max.X, y0+fitH), item)
		} else {
			drawSampleThumbArtwork(card, thumbRect, item)
		}
	}

	// Right Content Area
	contentX := thumbRect.Max.X + st.ThumbTextGap
	contentY := inY + 5
	if innerPad >= 6 {
		contentY = inY
	}
	contentRight := w - maxInt(innerPad, 8)
	contentBottom := h - maxInt(innerPad, 6)
	contentW := contentRight - contentX
	if contentW < 80 {
		return card
	}

	// Pre-measure status badges (applying custom user labels) so title/body avoid collisions
	badgeFace := ResolveFontFace(st.BadgeStyle.FontName, st.BadgeStyle.FontSize)
	badgeH := int(math.Ceil(st.BadgeStyle.FontSize)) + 6
	type measuredBadge struct {
		key  string
		text string
		w    int
	}
	var badges []measuredBadge
	totalBadgesW := 0
	for _, b := range item.Badges {
		b = strings.TrimSpace(b)
		if b == "" || !isBadgeVisible(b, st.BadgeStyle.Hidden) {
			continue
		}
		disp := resolveBadgeDisplayText(b, st.BadgeStyle.Labels)
		if disp == "" {
			continue
		}
		tw := measureText(badgeFace, disp)
		bw := tw + 12
		if len(badges) > 0 {
			totalBadgesW += st.BadgeStyle.Gap
		}
		totalBadgesW += bw
		badges = append(badges, measuredBadge{key: b, text: disp, w: bw})
	}

	// Compute title row bounds & reserve space for top/bottom badges
	titleX := contentX
	titleMaxW := contentW
	bodyBottom := contentBottom

	if len(badges) > 0 {
		if st.BadgeStyle.PosV == BadgePosTop {
			if st.BadgeStyle.PosH == BadgePosRight {
				avail := contentW - totalBadgesW - st.BadgeStyle.StartPadX - 6
				if avail > 70 {
					titleMaxW = avail
				}
			} else {
				// Top-left badges sit on the left of the header area; title shifts right if room, else drops below
				avail := contentW - totalBadgesW - st.BadgeStyle.StartPadX - 8
				if avail > 120 {
					titleX = contentX + st.BadgeStyle.StartPadX + totalBadgesW + 8
					titleMaxW = avail
				} else {
					contentY += badgeH + st.BadgeStyle.StartPadY + 2
				}
			}
		} else {
			bodyBottom -= badgeH + st.BadgeStyle.StartPadY + 4
		}
	}

	// Draw Game Title
	titleFace := ResolveFontFace(st.TitleStyle.FontName, st.TitleStyle.FontSize)
	titleCol := parseHexColor(st.TitleStyle.Color, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	titleAsc := titleFace.Metrics().Ascent.Ceil()
	titleBaseY := contentY + titleAsc
	drawTextEllipsis(card, titleFace, item.Title, titleX, titleBaseY, titleCol, false, titleMaxW)

	// Subtle divider line beneath title
	subTop := contentY + int(math.Ceil(st.TitleStyle.LineHeight)) + 2
	if subTop < contentY+titleAsc+4 {
		subTop = contentY + titleAsc + 4
	}
	drawHLine(card, contentX, contentRight, subTop-2, color.NRGBA{R: 255, G: 255, B: 255, A: 22})

	// Lower Split: Left Mini-Column (Top 2 Tags + Original Price + Sale Price) | Right Commentary (Headline + Body)
	metaW := 102
	if contentW < 280 {
		metaW = 86
	}
	if metaW > contentW/2 {
		metaW = contentW / 3
	}

	metaY := subTop + 2
	tagFace := ResolveFontFace(DefaultBoldFontName, 10.5)
	tagPillH := 19
	for _, tg := range item.PrimaryTags {
		tg = strings.TrimSpace(tg)
		if tg == "" {
			continue
		}
		if metaY+tagPillH > bodyBottom-36 {
			break
		}
		pillRect := image.Rect(contentX, metaY, contentX+metaW, metaY+tagPillH)
		fillRoundedRect(card, pillRect, 3, color.NRGBA{R: 12, G: 19, B: 27, A: 230})
		strokeRoundedRect(card, pillRect, 3, color.NRGBA{R: 92, G: 112, B: 132, A: 180})
		drawTextCenteredEllipsis(card, tagFace, tg, pillRect, color.NRGBA{R: 226, G: 234, B: 242, A: 255}, false)
		metaY += tagPillH + 3
	}

	// Price pills placed neatly below the 2 tags (anchored smoothly within meta column)
	priceGap := 4
	origH := 22
	saleH := 24
	if metaY+origH+saleH+priceGap > bodyBottom {
		origH = 19
		saleH = 21
	}

	if strings.TrimSpace(item.OriginalPrice) != "" {
		origRect := image.Rect(contentX, metaY, contentX+metaW, metaY+origH)
		drawPriceBox(card, origRect, item.OriginalPrice, st.OrigPriceStyle)
		metaY += origH + priceGap
	}
	if strings.TrimSpace(item.SalePrice) != "" {
		saleRect := image.Rect(contentX, metaY, contentX+metaW, metaY+saleH)
		drawPriceBox(card, saleRect, item.SalePrice, st.SalePriceStyle)
	}

	// Right Commentary Column: Headline + Body
	textX := contentX + metaW + 10
	textW := contentRight - textX
	curY := subTop + 2

	if textW > 40 {
		// Headline
		if strings.TrimSpace(item.Headline) != "" {
			headFace := ResolveFontFace(st.HeadingStyle.FontName, st.HeadingStyle.FontSize)
			headCol := parseHexColor(st.HeadingStyle.Color, color.NRGBA{R: 242, G: 201, B: 76, A: 255})
			headAsc := headFace.Metrics().Ascent.Ceil()
			headLineH := int(math.Ceil(st.HeadingStyle.LineHeight))
			if headLineH < headAsc+2 {
				headLineH = headAsc + 2
			}
			headLines := wrapTextPx(headFace, item.Headline, textW, 2)
			for _, ln := range headLines {
				if curY+headAsc > bodyBottom {
					break
				}
				drawTextLine(card, headFace, ln, textX, curY+headAsc, headCol, false, textW)
				curY += headLineH
			}
			curY += 2
		}

		// Body
		if strings.TrimSpace(item.Body) != "" && curY < bodyBottom {
			bodyFace := ResolveFontFace(st.BodyStyle.FontName, st.BodyStyle.FontSize)
			bodyCol := parseHexColor(st.BodyStyle.Color, color.NRGBA{R: 216, G: 226, B: 236, A: 255})
			bodyAsc := bodyFace.Metrics().Ascent.Ceil()
			bodyLineH := int(math.Ceil(st.BodyStyle.LineHeight))
			if bodyLineH < bodyAsc+2 {
				bodyLineH = bodyAsc + 2
			}
			maxBodyLines := (bodyBottom - curY) / bodyLineH
			if maxBodyLines < 1 && curY+bodyAsc <= bodyBottom+2 {
				maxBodyLines = 1
			}
			if maxBodyLines > 0 {
				bodyLines := wrapTextPx(bodyFace, item.Body, textW, maxBodyLines)
				for _, ln := range bodyLines {
					if curY+bodyAsc > bodyBottom+2 {
						break
					}
					drawTextLine(card, bodyFace, ln, textX, curY+bodyAsc, bodyCol, false, textW)
					curY += bodyLineH
				}
			}
		}
	}

	// Draw Status Badges (日本語対応 / 最安値 / 最安更新 / コントローラー対応 / VR対応 etc.)
	if len(badges) > 0 {
		var by int
		if st.BadgeStyle.PosV == BadgePosTop {
			by = inY + st.BadgeStyle.StartPadY
		} else {
			by = h - innerPad - st.BadgeStyle.StartPadY - badgeH
		}

		var bx int
		if st.BadgeStyle.PosH == BadgePosRight {
			bx = w - innerPad - st.BadgeStyle.StartPadX - totalBadgesW
			if bx < contentX {
				bx = contentX
			}
		} else {
			bx = contentX + st.BadgeStyle.StartPadX
		}

		for _, b := range badges {
			if bx+b.w > w-innerPad {
				break
			}
			rect := image.Rect(bx, by, bx+b.w, by+badgeH)
			bgCol, fgCol := badgeColorsForLabel(b.key, st.BadgeStyle.Colors)
			fillRoundedRect(card, rect, st.BadgeStyle.CornerRadius, bgCol)
			drawTextCenteredEllipsis(card, badgeFace, b.text, rect, fgCol, false)
			bx += b.w + st.BadgeStyle.Gap
		}
	}

	return card
}

func drawPriceBox(dst *image.RGBA, rect image.Rectangle, text string, ps PriceStyle) {
	rawBg := strings.ToLower(strings.TrimSpace(ps.BgColor))
	if rawBg != "transparent" && rawBg != "none" {
		bgCol := parseHexColor(ps.BgColor, color.NRGBA{R: 138, G: 148, B: 160, A: 255})
		fillRoundedRect(dst, rect, 4, bgCol)
	}
	fgCol := parseHexColor(ps.TextColor, color.NRGBA{R: 17, G: 24, B: 39, A: 255})

	fontName := DefaultRegularFontName
	if ps.Bold {
		fontName = DefaultBoldFontName
	}
	size := float64(rect.Dy()) * 0.62
	if size < 11 {
		size = 11
	}
	if size > 18 {
		size = 18
	}
	face := ResolveFontFace(fontName, size)
	drawTextCenteredEllipsis(dst, face, text, rect, fgCol, ps.Bold)

	switch ps.DisplayMode {
	case PriceModeSlash:
		// Crisp diagonal slash from bottom-left to top-right
		drawThickLine(dst,
			float64(rect.Min.X+8), float64(rect.Max.Y-4),
			float64(rect.Max.X-8), float64(rect.Min.Y+4),
			1.8, color.NRGBA{R: 220, G: 38, B: 38, A: 235})
	case PriceModeStrike:
		midY := float64(rect.Min.Y+rect.Max.Y) / 2.0
		drawThickLine(dst,
			float64(rect.Min.X+6), midY,
			float64(rect.Max.X-6), midY,
			1.6, fgCol)
	}
}

func isBadgeVisible(raw string, hidden BadgeHidden) bool {
	switch {
	case strings.Contains(raw, "日本語"):
		return !hidden.Japanese
	case strings.Contains(raw, "最安更新") || strings.Contains(raw, "価格更新"):
		return !hidden.NewLow
	case strings.Contains(raw, "最安"):
		return !hidden.Lowest
	case strings.Contains(raw, "コントローラー"):
		return !hidden.Controller
	case strings.Contains(raw, "VR"):
		return !hidden.VR
	case strings.Contains(raw, "早期"):
		return !hidden.EarlyAccess
	default:
		return !hidden.Custom
	}
}

func resolveBadgeDisplayText(raw string, labels BadgeLabels) string {
	switch raw {
	case "日本語対応":
		if s := strings.TrimSpace(labels.Japanese); s != "" {
			return s
		}
	case "最安値":
		if s := strings.TrimSpace(labels.Lowest); s != "" {
			return s
		}
	case "最安更新", "価格更新":
		if s := strings.TrimSpace(labels.NewLow); s != "" {
			return s
		}
	case "コントローラー対応":
		if s := strings.TrimSpace(labels.Controller); s != "" {
			return s
		}
	case "VR対応":
		if s := strings.TrimSpace(labels.VR); s != "" {
			return s
		}
	case "早期アクセス":
		if s := strings.TrimSpace(labels.EarlyAccess); s != "" {
			return s
		}
	}
	return raw
}

func badgeColorsForLabel(label string, colors BadgeColors) (bg, fg color.NRGBA) {
	fg = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	switch {
	case strings.Contains(label, "日本語"):
		return parseHexColor(colors.Japanese, color.NRGBA{R: 214, G: 102, B: 28, A: 255}), fg
	case strings.Contains(label, "最安更新") || strings.Contains(label, "価格更新"):
		return parseHexColor(colors.NewLow, color.NRGBA{R: 196, G: 112, B: 0, A: 255}), fg
	case strings.Contains(label, "最安"):
		return parseHexColor(colors.Lowest, color.NRGBA{R: 18, G: 136, B: 118, A: 255}), fg
	case strings.Contains(label, "コントローラー"):
		return parseHexColor(colors.Controller, color.NRGBA{R: 37, G: 99, B: 190, A: 255}), fg
	case strings.Contains(label, "VR"):
		return parseHexColor(colors.VR, color.NRGBA{R: 118, G: 66, B: 204, A: 255}), fg
	case strings.Contains(label, "早期"):
		return parseHexColor(colors.EarlyAccess, color.NRGBA{R: 14, G: 132, B: 194, A: 255}), fg
	default:
		return parseHexColor(colors.Custom, color.NRGBA{R: 72, G: 88, B: 106, A: 255}), fg
	}
}

func drawSampleThumbArtwork(dst *image.RGBA, rect image.Rectangle, item ListItem) {
	// Deterministic stylish gradient per game AppID/title so sample previews look vibrant even offline
	seed := item.AppID
	if seed == 0 {
		for _, r := range item.Title {
			seed = seed*31 + int(r)
		}
	}
	palettes := [][2]color.NRGBA{
		{{R: 135, G: 28, B: 38, A: 255}, {R: 28, G: 18, B: 34, A: 255}},
		{{R: 28, G: 82, B: 136, A: 255}, {R: 16, G: 32, B: 56, A: 255}},
		{{R: 118, G: 68, B: 28, A: 255}, {R: 28, G: 24, B: 36, A: 255}},
		{{R: 32, G: 106, B: 92, A: 255}, {R: 16, G: 34, B: 46, A: 255}},
		{{R: 88, G: 44, B: 132, A: 255}, {R: 22, G: 18, B: 44, A: 255}},
		{{R: 44, G: 96, B: 52, A: 255}, {R: 18, G: 36, B: 32, A: 255}},
	}
	if seed < 0 {
		seed = -seed
	}
	pal := palettes[seed%len(palettes)]
	w := float64(maxInt(1, rect.Dx()))
	h := float64(maxInt(1, rect.Dy()))
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		ty := float64(y-rect.Min.Y) / h
		for x := rect.Min.X; x < rect.Max.X; x++ {
			tx := float64(x-rect.Min.X) / w
			t := 0.55*tx + 0.45*ty
			dst.SetRGBA(x, y, color.RGBA{
				R: uint8(float64(pal[0].R)*(1-t) + float64(pal[1].R)*t),
				G: uint8(float64(pal[0].G)*(1-t) + float64(pal[1].G)*t),
				B: uint8(float64(pal[0].B)*(1-t) + float64(pal[1].B)*t),
				A: 255,
			})
		}
	}
	face := ResolveFontFace(DefaultBoldFontName, 16)
	drawTextCenteredEllipsis(dst, face, item.Title, rect.Inset(8), color.NRGBA{R: 255, G: 255, B: 255, A: 235}, true)
}

func drawImageFitWidth(dst *image.RGBA, dstRect image.Rectangle, src image.Image) {
	sb := src.Bounds()
	if sb.Empty() || dstRect.Empty() {
		return
	}
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	dw, dh := float64(dstRect.Dx()), float64(dstRect.Dy())

	// Fit proportionally to thumbnail width (and shrink if height would exceed dstRect).
	scale := dw / sw
	if sh*scale > dh {
		scale = dh / sh
	}
	outW := maxInt(1, int(math.Round(sw*scale)))
	outH := maxInt(1, int(math.Round(sh*scale)))
	x0 := dstRect.Min.X + (dstRect.Dx()-outW)/2
	y0 := dstRect.Min.Y + (dstRect.Dy()-outH)/2
	target := image.Rect(x0, y0, x0+outW, y0+outH)
	xdraw.CatmullRom.Scale(dst, target, src, sb, draw.Over, nil)
}

func drawImageCover(dst *image.RGBA, dstRect image.Rectangle, src image.Image) {
	sb := src.Bounds()
	if sb.Empty() || dstRect.Empty() {
		return
	}
	sw, sh := float64(sb.Dx()), float64(sb.Dy())
	dw, dh := float64(dstRect.Dx()), float64(dstRect.Dy())

	// Aspect-preserving cover crop
	scale := math.Max(dw/sw, dh/sh)
	cropW := dw / scale
	cropH := dh / scale
	cx := float64(sb.Min.X) + (sw-cropW)/2.0
	cy := float64(sb.Min.Y) + (sh-cropH)/2.0
	srcRect := image.Rect(
		int(math.Round(cx)),
		int(math.Round(cy)),
		int(math.Round(cx+cropW)),
		int(math.Round(cy+cropH)),
	).Intersect(sb)
	if srcRect.Empty() {
		srcRect = sb
	}
	xdraw.CatmullRom.Scale(dst, dstRect, src, srcRect, draw.Over, nil)
}

func roundedRectAlpha(x, y, w, h, r float64) float64 {
	if r <= 0 {
		if x >= 0 && x <= w && y >= 0 && y <= h {
			return 1
		}
		return 0
	}
	maxR := math.Min(w, h) / 2.0
	if r > maxR {
		r = maxR
	}
	px := math.Abs(x-w/2.0) - (w/2.0 - r)
	py := math.Abs(y-h/2.0) - (h/2.0 - r)
	dist := math.Hypot(math.Max(px, 0), math.Max(py, 0)) + math.Min(math.Max(px, py), 0) - r
	a := 0.5 - dist
	if a < 0 {
		return 0
	}
	if a > 1 {
		return 1
	}
	return a
}

func compositeRoundedCard(dst *image.RGBA, card *image.RGBA, ox, oy, radius int) {
	cw, ch := card.Bounds().Dx(), card.Bounds().Dy()
	w, h, r := float64(cw), float64(ch), float64(radius)
	db := dst.Bounds()

	for y := 0; y < ch; y++ {
		dy := oy + y
		if dy < db.Min.Y || dy >= db.Max.Y {
			continue
		}
		for x := 0; x < cw; x++ {
			dx := ox + x
			if dx < db.Min.X || dx >= db.Max.X {
				continue
			}
			a := roundedRectAlpha(float64(x)+0.5, float64(y)+0.5, w, h, r)
			if a <= 0 {
				continue
			}
			srcIdx := card.PixOffset(x, y)
			sr, sg, sb := float64(card.Pix[srcIdx]), float64(card.Pix[srcIdx+1]), float64(card.Pix[srcIdx+2])
			dstIdx := dst.PixOffset(dx, dy)
			if a >= 0.999 {
				dst.Pix[dstIdx] = uint8(sr)
				dst.Pix[dstIdx+1] = uint8(sg)
				dst.Pix[dstIdx+2] = uint8(sb)
				dst.Pix[dstIdx+3] = 255
			} else {
				dr, dg, dbv := float64(dst.Pix[dstIdx]), float64(dst.Pix[dstIdx+1]), float64(dst.Pix[dstIdx+2])
				dst.Pix[dstIdx] = uint8(sr*a + dr*(1-a))
				dst.Pix[dstIdx+1] = uint8(sg*a + dg*(1-a))
				dst.Pix[dstIdx+2] = uint8(sb*a + dbv*(1-a))
				dst.Pix[dstIdx+3] = 255
			}
		}
	}

	// Subtle crisp 1px outer card border
	strokeRoundedRect(dst, image.Rect(ox, oy, ox+cw, oy+ch), radius, color.NRGBA{R: 255, G: 255, B: 255, A: 32})
}

func drawRoundedShadow(dst *image.RGBA, rect image.Rectangle, radius, blur int) {
	if blur <= 0 {
		return
	}
	spread := blur
	offY := maxInt(2, blur/3)
	minX := rect.Min.X - spread
	maxX := rect.Max.X + spread
	minY := rect.Min.Y - spread + offY
	maxY := rect.Max.Y + spread + offY

	w, h, r := float64(rect.Dx()), float64(rect.Dy()), float64(radius)
	if r > math.Min(w, h)/2.0 {
		r = math.Min(w, h) / 2.0
	}
	cx := float64(rect.Min.X) + w/2.0
	cy := float64(rect.Min.Y+offY) + h/2.0
	db := dst.Bounds()
	blurF := float64(blur)

	for y := minY; y < maxY; y++ {
		if y < db.Min.Y || y >= db.Max.Y {
			continue
		}
		for x := minX; x < maxX; x++ {
			if x < db.Min.X || x >= db.Max.X {
				continue
			}
			px := math.Abs(float64(x)+0.5-cx) - (w/2.0 - r)
			py := math.Abs(float64(y)+0.5-cy) - (h/2.0 - r)
			dist := math.Hypot(math.Max(px, 0), math.Max(py, 0)) + math.Min(math.Max(px, py), 0) - r
			if dist > blurF {
				continue
			}
			var alpha float64
			if dist <= 0 {
				alpha = 0.42
			} else {
				t := 1.0 - dist/blurF
				alpha = 0.42 * t * t
			}
			blendPixel(dst, x, y, color.NRGBA{R: 0, G: 0, B: 0, A: uint8(alpha * 255)})
		}
	}
}

func fillRoundedRect(dst *image.RGBA, rect image.Rectangle, radius int, col color.NRGBA) {
	w, h, r := float64(rect.Dx()), float64(rect.Dy()), float64(radius)
	db := dst.Bounds()
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		if y < db.Min.Y || y >= db.Max.Y {
			continue
		}
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if x < db.Min.X || x >= db.Max.X {
				continue
			}
			a := roundedRectAlpha(float64(x-rect.Min.X)+0.5, float64(y-rect.Min.Y)+0.5, w, h, r)
			if a <= 0 {
				continue
			}
			c := col
			c.A = uint8(float64(col.A) * a)
			blendPixel(dst, x, y, c)
		}
	}
}

func strokeRoundedRect(dst *image.RGBA, rect image.Rectangle, radius int, col color.NRGBA) {
	w, h, r := float64(rect.Dx()), float64(rect.Dy()), float64(radius)
	if r > math.Min(w, h)/2.0 {
		r = math.Min(w, h) / 2.0
	}
	db := dst.Bounds()
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		if y < db.Min.Y || y >= db.Max.Y {
			continue
		}
		for x := rect.Min.X; x < rect.Max.X; x++ {
			if x < db.Min.X || x >= db.Max.X {
				continue
			}
			px := math.Abs(float64(x-rect.Min.X)+0.5-w/2.0) - (w/2.0 - r)
			py := math.Abs(float64(y-rect.Min.Y)+0.5-h/2.0) - (h/2.0 - r)
			dist := math.Hypot(math.Max(px, 0), math.Max(py, 0)) + math.Min(math.Max(px, py), 0) - r
			ring := 1.0 - math.Abs(dist+0.5)
			if ring <= 0 {
				continue
			}
			if ring > 1 {
				ring = 1
			}
			c := col
			c.A = uint8(float64(col.A) * ring)
			blendPixel(dst, x, y, c)
		}
	}
}

func drawHLine(dst *image.RGBA, x0, x1, y int, col color.NRGBA) {
	db := dst.Bounds()
	if y < db.Min.Y || y >= db.Max.Y {
		return
	}
	for x := x0; x < x1; x++ {
		if x >= db.Min.X && x < db.Max.X {
			blendPixel(dst, x, y, col)
		}
	}
}

func drawThickLine(dst *image.RGBA, x0, y0, x1, y1, thickness float64, col color.NRGBA) {
	dx, dy := x1-x0, y1-y0
	segLenSq := dx*dx + dy*dy
	if segLenSq <= 0 {
		return
	}
	half := thickness / 2.0
	minX := int(math.Floor(math.Min(x0, x1) - half - 1))
	maxX := int(math.Ceil(math.Max(x0, x1) + half + 1))
	minY := int(math.Floor(math.Min(y0, y1) - half - 1))
	maxY := int(math.Ceil(math.Max(y0, y1) + half + 1))
	db := dst.Bounds()

	for y := minY; y <= maxY; y++ {
		if y < db.Min.Y || y >= db.Max.Y {
			continue
		}
		for x := minX; x <= maxX; x++ {
			if x < db.Min.X || x >= db.Max.X {
				continue
			}
			px, py := float64(x)+0.5, float64(y)+0.5
			t := ((px-x0)*dx + (py-y0)*dy) / segLenSq
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			dist := math.Hypot(px-(x0+t*dx), py-(y0+t*dy))
			a := half + 0.5 - dist
			if a <= 0 {
				continue
			}
			if a > 1 {
				a = 1
			}
			c := col
			c.A = uint8(float64(col.A) * a)
			blendPixel(dst, x, y, c)
		}
	}
}

func blendPixel(dst *image.RGBA, x, y int, src color.NRGBA) {
	if src.A == 0 {
		return
	}
	idx := dst.PixOffset(x, y)
	if src.A == 255 {
		dst.Pix[idx] = src.R
		dst.Pix[idx+1] = src.G
		dst.Pix[idx+2] = src.B
		dst.Pix[idx+3] = 255
		return
	}
	a := float64(src.A) / 255.0
	inv := 1.0 - a
	dst.Pix[idx] = uint8(float64(src.R)*a + float64(dst.Pix[idx])*inv)
	dst.Pix[idx+1] = uint8(float64(src.G)*a + float64(dst.Pix[idx+1])*inv)
	dst.Pix[idx+2] = uint8(float64(src.B)*a + float64(dst.Pix[idx+2])*inv)
	dst.Pix[idx+3] = 255
}

func measureText(face font.Face, text string) int {
	return font.MeasureString(face, text).Ceil()
}

func drawTextLine(dst *image.RGBA, face font.Face, text string, x, baseY int, col color.NRGBA, fauxBold bool, maxW int) {
	if text == "" {
		return
	}
	if maxW > 0 {
		text = truncateTextToWidth(face, text, maxW)
	}
	d := &font.Drawer{
		Dst:  dst,
		Src:  &image.Uniform{C: col},
		Face: face,
		Dot:  fixed.P(x, baseY),
	}
	d.DrawString(text)
	if fauxBold {
		d.Dot = fixed.P(x+1, baseY)
		d.DrawString(text)
	}
}

func drawTextEllipsis(dst *image.RGBA, face font.Face, text string, x, baseY int, col color.NRGBA, fauxBold bool, maxW int) {
	text = truncateTextToWidth(face, text, maxW)
	drawTextLine(dst, face, text, x, baseY, col, fauxBold, 0)
}

func drawTextCenteredEllipsis(dst *image.RGBA, face font.Face, text string, rect image.Rectangle, col color.NRGBA, fauxBold bool) {
	availW := rect.Dx() - 6
	if availW < 10 {
		availW = rect.Dx()
	}
	text = truncateTextToWidth(face, text, availW)
	tw := measureText(face, text)
	x := rect.Min.X + (rect.Dx()-tw)/2
	m := face.Metrics()
	asc := m.Ascent.Ceil()
	desc := m.Descent.Ceil()
	baseY := rect.Min.Y + (rect.Dy()+asc-desc)/2
	drawTextLine(dst, face, text, x, baseY, col, fauxBold, 0)
}

func truncateTextToWidth(face font.Face, text string, maxW int) string {
	if maxW <= 0 || measureText(face, text) <= maxW {
		return text
	}
	runes := []rune(text)
	ellW := measureText(face, "…")
	for len(runes) > 0 {
		runes = runes[:len(runes)-1]
		if measureText(face, string(runes))+ellW <= maxW {
			return string(runes) + "…"
		}
	}
	return "…"
}

// wrapTextPx wraps Japanese and English text cleanly to fit maxW pixels, capped at maxLines.
func wrapTextPx(face font.Face, text string, maxW int, maxLines int) []string {
	if maxW <= 20 || maxLines <= 0 {
		return nil
	}
	paragraphs := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string

	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		runes := []rune(para)
		for len(runes) > 0 {
			if len(out) == maxLines-1 {
				out = append(out, truncateTextToWidth(face, string(runes), maxW))
				return out
			}
			// Find longest prefix that fits maxW
			cut := len(runes)
			for i := 1; i <= len(runes); i++ {
				if measureText(face, string(runes[:i])) > maxW {
					cut = i - 1
					break
				}
			}
			if cut <= 0 {
				cut = 1
			}
			// Japanese kinsoku: avoid leaving line-start forbidden punctuation on next line
			if cut < len(runes) && isLineStartForbidden(runes[cut]) && cut > 2 {
				cut--
			}
			out = append(out, strings.TrimRight(string(runes[:cut]), " "))
			runes = []rune(strings.TrimLeft(string(runes[cut:]), " "))
		}
	}
	return out
}

func isLineStartForbidden(r rune) bool {
	return strings.ContainsRune("、。，．・：；！？）」』】〕〉》）］｝ー〜…", r)
}

// parseHexColor parses "#RRGGBB", "RRGGBB", or "#RRGGBBAA".
func parseHexColor(raw string, fallback color.NRGBA) color.NRGBA {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
	if len(s) == 3 {
		s = fmt.Sprintf("%c%c%c%c%c%c", s[0], s[0], s[1], s[1], s[2], s[2])
	}
	if len(s) != 6 && len(s) != 8 {
		return fallback
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return fallback
	}
	if len(s) == 6 {
		return color.NRGBA{
			R: uint8((v >> 16) & 0xFF),
			G: uint8((v >> 8) & 0xFF),
			B: uint8(v & 0xFF),
			A: 255,
		}
	}
	return color.NRGBA{
		R: uint8((v >> 24) & 0xFF),
		G: uint8((v >> 16) & 0xFF),
		B: uint8((v >> 8) & 0xFF),
		A: uint8(v & 0xFF),
	}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
