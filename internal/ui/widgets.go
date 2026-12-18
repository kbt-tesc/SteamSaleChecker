package ui

import (
	"fmt"
	"image"
	"image/color"
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// tappableThumb is a clickable thumbnail image with optional highlight border and video play badge.
type tappableThumb struct {
	widget.BaseWidget
	img        *canvas.Image
	border     *canvas.Rectangle
	videoBadge *fyne.Container
	minSize    fyne.Size
	onTapped   func()
}

func newTappableThumb(placeholder image.Image, minSize fyne.Size, isVideo bool, onTapped func()) *tappableThumb {
	t := &tappableThumb{
		img:      canvas.NewImageFromImage(placeholder),
		border:   canvas.NewRectangle(color.Transparent),
		minSize:  minSize,
		onTapped: onTapped,
	}
	t.img.FillMode = canvas.ImageFillContain
	t.img.SetMinSize(minSize)
	t.border.CornerRadius = 4
	t.border.StrokeWidth = 2
	t.border.StrokeColor = color.Transparent

	if isVideo {
		bg := canvas.NewRectangle(color.NRGBA{R: 16, G: 24, B: 34, A: 215})
		bg.CornerRadius = 4
		tri := canvas.NewImageFromImage(makePlayTriangleImage(18, 18))
		tri.FillMode = canvas.ImageFillContain
		tri.SetMinSize(fyne.NewSize(10, 10))
		txt := canvas.NewText("動画", color.NRGBA{R: 102, G: 192, B: 244, A: 255})
		txt.TextSize = 11
		txt.TextStyle = fyne.TextStyle{Bold: true}
		row := container.NewHBox(container.NewCenter(tri), txt)
		pill := container.NewStack(bg, container.New(layout.NewCustomPaddedLayout(2, 2, 6, 6), row))
		t.videoBadge = container.NewCenter(pill)
	}

	t.ExtendBaseWidget(t)
	return t
}

func (t *tappableThumb) SetImage(im image.Image) {
	t.img.Image = im
	t.img.Refresh()
}

func (t *tappableThumb) SetActive(active bool) {
	if active {
		t.border.StrokeColor = color.NRGBA{R: 102, G: 192, B: 244, A: 255}
	} else {
		t.border.StrokeColor = color.NRGBA{R: 60, G: 78, B: 98, A: 140}
	}
	t.border.Refresh()
}

func (t *tappableThumb) Tapped(_ *fyne.PointEvent) {
	if t.onTapped != nil {
		t.onTapped()
	}
}

func (t *tappableThumb) CreateRenderer() fyne.WidgetRenderer {
	objs := []fyne.CanvasObject{t.img}
	if t.videoBadge != nil {
		objs = append(objs, t.videoBadge)
	}
	objs = append(objs, t.border)
	return widget.NewSimpleRenderer(container.NewStack(objs...))
}

// tappablePreview is a large clickable hero preview for screenshots (zoom) and trailers (play).
type tappablePreview struct {
	widget.BaseWidget
	img        *canvas.Image
	bg         *canvas.Rectangle
	centerPlay *fyne.Container
	hintText   *canvas.Text
	hintPill   *fyne.Container
	onTapped   func()
}

func newTappablePreview(placeholder image.Image, minSize fyne.Size, onTapped func()) *tappablePreview {
	bg := canvas.NewRectangle(color.NRGBA{R: 12, G: 18, B: 24, A: 255})
	bg.CornerRadius = 6

	img := canvas.NewImageFromImage(placeholder)
	img.FillMode = canvas.ImageFillContain
	img.SetMinSize(minSize)

	// Center play button overlay (shown only when a trailer is selected).
	// Use a dedicated supersampled white play triangle image instead of Unicode "▶"
	// so Windows emoji font metrics never shift the icon off-center.
	playBg := canvas.NewRectangle(color.NRGBA{R: 16, G: 24, B: 34, A: 210})
	playBg.CornerRadius = 26
	playBg.StrokeColor = color.NRGBA{R: 255, G: 255, B: 255, A: 90}
	playBg.StrokeWidth = 1.5
	playBg.SetMinSize(fyne.NewSize(72, 52))
	playIcon := canvas.NewImageFromImage(makePlayTriangleImage(48, 48))
	playIcon.FillMode = canvas.ImageFillContain
	playIcon.SetMinSize(fyne.NewSize(24, 24))
	centerPlay := container.NewCenter(container.NewStack(playBg, container.NewCenter(playIcon)))
	centerPlay.Hide()

	// Subtle bottom-right hint pill
	hintBg := canvas.NewRectangle(color.NRGBA{R: 12, G: 18, B: 26, A: 195})
	hintBg.CornerRadius = 4
	hintText := canvas.NewText("クリックで拡大", color.NRGBA{R: 225, G: 238, B: 250, A: 240})
	hintText.TextSize = 11
	hintText.TextStyle = fyne.TextStyle{Bold: true}
	hintInner := container.NewStack(hintBg, container.New(layout.NewCustomPaddedLayout(3, 3, 8, 8), hintText))
	hintPill := container.NewBorder(nil, container.NewHBox(layout.NewSpacer(), hintInner), nil, nil)
	hintPill.Hide()

	p := &tappablePreview{
		img:        img,
		bg:         bg,
		centerPlay: centerPlay,
		hintText:   hintText,
		hintPill:   hintPill,
		onTapped:   onTapped,
	}
	p.ExtendBaseWidget(p)
	return p
}

func (p *tappablePreview) SetImage(im image.Image) {
	p.img.Image = im
	p.img.Refresh()
}

func (p *tappablePreview) SetMode(hasMedia, isVideo bool, caption string) {
	if !hasMedia {
		p.centerPlay.Hide()
		p.hintPill.Hide()
		return
	}
	if isVideo {
		p.centerPlay.Show()
		if caption != "" {
			p.hintText.Text = "クリックで再生: " + caption
		} else {
			p.hintText.Text = "クリックで動画を再生"
		}
	} else {
		p.centerPlay.Hide()
		p.hintText.Text = "クリックで拡大表示"
	}
	p.hintText.Refresh()
	p.hintPill.Show()
}

func (p *tappablePreview) Tapped(_ *fyne.PointEvent) {
	if p.onTapped != nil {
		p.onTapped()
	}
}

func (p *tappablePreview) CreateRenderer() fyne.WidgetRenderer {
	padHint := container.New(layout.NewCustomPaddedLayout(6, 6, 8, 8), p.hintPill)
	return widget.NewSimpleRenderer(container.NewStack(p.bg, p.img, p.centerPlay, padHint))
}

// makePlayTriangleImage draws a crisp 4x-supersampled white right-pointing play triangle,
// optically centered inside (w x h) so it sits dead-center inside a circular/pill play button.
func makePlayTriangleImage(w, h int) image.Image {
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Optical centering: shift triangle slightly right (+4% width) to match visual center of mass.
	ax, ay := float64(w)*0.24, float64(h)*0.14
	bx, by := float64(w)*0.24, float64(h)*0.86
	cx, cy := float64(w)*0.86, float64(h)*0.50

	edge := func(px, py, x1, y1, x2, y2 float64) float64 {
		return (px-x1)*(y2-y1) - (py-y1)*(x2-x1)
	}
	inside := func(px, py float64) bool {
		e1 := edge(px, py, ax, ay, bx, by)
		e2 := edge(px, py, bx, by, cx, cy)
		e3 := edge(px, py, cx, cy, ax, ay)
		return (e1 >= 0 && e2 >= 0 && e3 >= 0) || (e1 <= 0 && e2 <= 0 && e3 <= 0)
	}

	const ss = 4
	const totalSamples = ss * ss
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			hits := 0
			for sy := 0; sy < ss; sy++ {
				py := float64(y) + (float64(sy)+0.5)/float64(ss)
				for sx := 0; sx < ss; sx++ {
					px := float64(x) + (float64(sx)+0.5)/float64(ss)
					if inside(px, py) {
						hits++
					}
				}
			}
			if hits > 0 {
				a := uint8((hits * 245) / totalSamples)
				dst.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: a})
			}
		}
	}
	return dst
}

// cardSurface wraps content inside a subtle elevated rounded card container.
type cardSurface struct {
	bg   *canvas.Rectangle
	root *fyne.Container
}

func newCardSurface(content fyne.CanvasObject, bgCol, borderCol color.Color, padTop, padSide float32) *cardSurface {
	bg := canvas.NewRectangle(bgCol)
	bg.CornerRadius = 7
	bg.StrokeWidth = 1
	bg.StrokeColor = borderCol

	padded := container.New(layout.NewCustomPaddedLayout(padTop, padTop, padSide, padSide), content)
	return &cardSurface{
		bg:   bg,
		root: container.NewStack(bg, padded),
	}
}

func (c *cardSurface) SetColors(bgCol, borderCol color.Color) {
	c.bg.FillColor = bgCol
	c.bg.StrokeColor = borderCol
	c.bg.Refresh()
}

// flowWrapLayout lays out children left-to-right using each child's natural MinSize
// and wraps cleanly onto the next row when a child exceeds the available width.
type flowWrapLayout struct {
	hGap      float32
	vGap      float32
	lastWidth float32
}

func newFlowWrapLayout(hGap, vGap float32, initialWidth ...float32) *flowWrapLayout {
	w := float32(420)
	if len(initialWidth) > 0 && initialWidth[0] > 0 {
		w = initialWidth[0]
	}
	return &flowWrapLayout{
		hGap:      hGap,
		vGap:      vGap,
		lastWidth: w,
	}
}

func (f *flowWrapLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	if size.Width > 0 {
		f.lastWidth = size.Width
	}
	maxW := size.Width
	if maxW <= 0 {
		maxW = f.lastWidth
	}

	var x, y, rowH float32
	for _, obj := range objects {
		if !obj.Visible() {
			continue
		}
		ms := obj.MinSize()
		w := ms.Width
		if w > maxW {
			w = maxW
		}
		if x > 0 && x+w > maxW {
			x = 0
			y += rowH + f.vGap
			rowH = 0
		}
		obj.Move(fyne.NewPos(x, y))
		obj.Resize(fyne.NewSize(w, ms.Height))
		x += w + f.hGap
		if ms.Height > rowH {
			rowH = ms.Height
		}
	}
}

func (f *flowWrapLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	maxW := f.lastWidth
	if maxW < 240 {
		maxW = 240
	}

	var x, y, rowH, maxItemW float32
	for _, obj := range objects {
		if !obj.Visible() {
			continue
		}
		ms := obj.MinSize()
		if ms.Width > maxItemW {
			maxItemW = ms.Width
		}
		w := ms.Width
		if w > maxW {
			w = maxW
		}
		if x > 0 && x+w > maxW {
			x = 0
			y += rowH + f.vGap
			rowH = 0
		}
		x += w + f.hGap
		if ms.Height > rowH {
			rowH = ms.Height
		}
	}
	totalH := y + rowH
	// Return the widest single child as minimum width (never the full unwrapped row width),
	// so widening the window into a single line never prevents shrinking it back down.
	return fyne.NewSize(maxItemW, totalH)
}

// fixedWidthLayout constrains a single child (e.g. a compact widget.Select) to a specific width
// while keeping its natural height, avoiding Fyne's oversized default Select placeholder width.
type fixedWidthLayout struct {
	width float32
}

func (l *fixedWidthLayout) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	w := l.width
	if size.Width > 0 && size.Width < w {
		w = size.Width
	}
	for _, o := range objects {
		o.Move(fyne.NewPos(0, 0))
		o.Resize(fyne.NewSize(w, size.Height))
	}
}

func (l *fixedWidthLayout) MinSize(objects []fyne.CanvasObject) fyne.Size {
	var h float32
	for _, o := range objects {
		if ms := o.MinSize(); ms.Height > h {
			h = ms.Height
		}
	}
	return fyne.NewSize(l.width, h)
}

func wrapCompactSelect(sel *widget.Select, width float32) fyne.CanvasObject {
	sel.PlaceHolder = ""
	return container.New(&fixedWidthLayout{width: width}, sel)
}

const wheelScrollMultiplier float32 = 3.0

// fastVScroll is a vertical scroll container that multiplies mouse wheel scroll speed.
type fastVScroll struct {
	container.Scroll
	multiplier float32
}

func newFastVScroll(content fyne.CanvasObject, multiplier float32) *fastVScroll {
	if multiplier <= 0 {
		multiplier = 1
	}
	s := &fastVScroll{
		Scroll: container.Scroll{
			Direction: container.ScrollVerticalOnly,
			Content:   content,
		},
		multiplier: multiplier,
	}
	s.ExtendBaseWidget(s)
	return s
}

func (s *fastVScroll) Scrolled(ev *fyne.ScrollEvent) {
	if ev == nil {
		return
	}
	scaled := *ev
	scaled.Scrolled.DY *= s.multiplier
	s.Scroll.Scrolled(&scaled)
}

// listScrollWrapper wraps a widget.List row so mouse wheel events over the row
// scroll the owning list by the configured multiplier, and handles both left-click
// selection (Tapped) and right-click context menus (TappedSecondary).
// Note: Fyne's click hit-testing matches Tappable and SecondaryTappable in a single pass,
// so any widget implementing SecondaryTappable MUST also implement Tappable to forward left-clicks.
type listScrollWrapper struct {
	widget.BaseWidget
	content           fyne.CanvasObject
	getList           func() *widget.List
	multiplier        float32
	onTapped          func()
	onSecondaryTapped func(*fyne.PointEvent)
}

func newListScrollWrapper(content fyne.CanvasObject, getList func() *widget.List, multiplier float32) *listScrollWrapper {
	if multiplier <= 0 {
		multiplier = 1
	}
	w := &listScrollWrapper{
		content:    content,
		getList:    getList,
		multiplier: multiplier,
	}
	w.ExtendBaseWidget(w)
	return w
}

func (w *listScrollWrapper) Scrolled(ev *fyne.ScrollEvent) {
	if ev == nil || w.getList == nil {
		return
	}
	list := w.getList()
	if list == nil {
		return
	}
	next := list.GetScrollOffset() - ev.Scrolled.DY*w.multiplier
	list.ScrollToOffset(next)
}

func (w *listScrollWrapper) Tapped(_ *fyne.PointEvent) {
	if w.onTapped != nil {
		w.onTapped()
	}
}

func (w *listScrollWrapper) TappedSecondary(ev *fyne.PointEvent) {
	if w.onSecondaryTapped != nil {
		w.onSecondaryTapped(ev)
	}
}

func (w *listScrollWrapper) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(w.content)
}

// colorSwatchButton is a clickable rounded color preview square that opens a color picker.
type colorSwatchButton struct {
	widget.BaseWidget
	rect     *canvas.Rectangle
	onTapped func()
}

func newColorSwatchButton(initial color.Color, onTapped func()) *colorSwatchButton {
	r := canvas.NewRectangle(initial)
	r.CornerRadius = 5
	r.StrokeWidth = 1.5
	r.StrokeColor = color.NRGBA{R: 160, G: 176, B: 192, A: 200}
	r.SetMinSize(fyne.NewSize(32, 32))

	b := &colorSwatchButton{
		rect:     r,
		onTapped: onTapped,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *colorSwatchButton) SetColor(c color.Color) {
	b.rect.FillColor = c
	b.rect.Refresh()
}

func (b *colorSwatchButton) Tapped(_ *fyne.PointEvent) {
	if b.onTapped != nil {
		b.onTapped()
	}
}

func (b *colorSwatchButton) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(b.rect)
}

// colorHexField pairs a half-width ASCII HEX input with a live clickable color picker swatch
// and a compact one-click reset button back to that field's default color.
type colorHexField struct {
	entry      *imeEntry
	swatch     *colorSwatchButton
	resetBtn   *widget.Button
	defaultHex string
	root       *fyne.Container
}

func newColorHexField(w fyne.Window, defaultHex string, onChange func()) *colorHexField {
	f := &colorHexField{
		entry:      newASCIIEntry(w),
		defaultHex: defaultHex,
	}
	f.entry.SetPlaceHolder("#RRGGBB")

	f.swatch = newColorSwatchButton(parseUIHexColor(defaultHex, color.NRGBA{R: 60, G: 72, B: 88, A: 255}), func() {
		curCol := parseUIHexColor(f.entry.Text, parseUIHexColor(defaultHex, color.NRGBA{R: 76, G: 107, B: 34, A: 255}))
		showColorPickerDialog(w, curCol, func(n color.NRGBA) {
			hex := fmt.Sprintf("#%02X%02X%02X", n.R, n.G, n.B)
			f.SetText(hex)
		})
	})

	f.resetBtn = widget.NewButtonWithIcon("", theme.ContentUndoIcon(), func() {
		if f.defaultHex != "" {
			f.SetText(f.defaultHex)
		}
	})
	f.resetBtn.Importance = widget.LowImportance

	f.entry.OnChanged = func(s string) {
		f.syncSwatch(s)
		if onChange != nil {
			onChange()
		}
	}

	rightControls := container.NewHBox(f.swatch, f.resetBtn)
	f.root = container.NewBorder(nil, nil, nil, rightControls, f.entry)
	return f
}

func (f *colorHexField) syncSwatch(raw string) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "transparent" || trimmed == "none" {
		f.swatch.SetColor(color.Transparent)
		return
	}
	f.swatch.SetColor(parseUIHexColor(raw, color.NRGBA{R: 60, G: 72, B: 88, A: 255}))
}

func (f *colorHexField) Text() string {
	return f.entry.Text
}

func (f *colorHexField) SetText(s string) {
	f.entry.SetText(s)
	f.syncSwatch(s)
}

func (f *colorHexField) Object() fyne.CanvasObject {
	return f.root
}

func parseUIHexColor(raw string, fallback color.NRGBA) color.NRGBA {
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
