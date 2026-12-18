package ui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"
)

// rgbToHSL converts an RGB color into HSL (h in [0,360), s in [0,1], l in [0,1]).
func rgbToHSL(c color.NRGBA) (h, s, l float64) {
	r := float64(c.R) / 255.0
	g := float64(c.G) / 255.0
	b := float64(c.B) / 255.0

	maxC := math.Max(r, math.Max(g, b))
	minC := math.Min(r, math.Min(g, b))
	l = (maxC + minC) / 2.0

	d := maxC - minC
	if d == 0 {
		return 0, 0, l
	}
	if l < 0.5 {
		s = d / (maxC + minC)
	} else {
		s = d / (2.0 - maxC - minC)
	}

	switch maxC {
	case r:
		h = (g - b) / d
		if g < b {
			h += 6.0
		}
	case g:
		h = (b-r)/d + 2.0
	default:
		h = (r-g)/d + 4.0
	}
	h *= 60.0
	if h >= 360.0 {
		h -= 360.0
	}
	return h, s, l
}

// hslToRGB converts HSL (h in [0,360), s in [0,1], l in [0,1]) into opaque NRGBA.
func hslToRGB(h, s, l float64) color.NRGBA {
	h = math.Mod(h, 360.0)
	if h < 0 {
		h += 360.0
	}
	s = clamp01(s)
	l = clamp01(l)

	if s == 0 {
		v := uint8(math.Round(l * 255.0))
		return color.NRGBA{R: v, G: v, B: v, A: 255}
	}

	var q float64
	if l < 0.5 {
		q = l * (1.0 + s)
	} else {
		q = l + s - l*s
	}
	p := 2.0*l - q
	hk := h / 360.0

	hue2rgb := func(t float64) float64 {
		if t < 0 {
			t += 1.0
		}
		if t > 1 {
			t -= 1.0
		}
		switch {
		case t < 1.0/6.0:
			return p + (q-p)*6.0*t
		case t < 1.0/2.0:
			return q
		case t < 2.0/3.0:
			return p + (q-p)*(2.0/3.0-t)*6.0
		default:
			return p
		}
	}

	return color.NRGBA{
		R: uint8(math.Round(hue2rgb(hk+1.0/3.0) * 255.0)),
		G: uint8(math.Round(hue2rgb(hk) * 255.0)),
		B: uint8(math.Round(hue2rgb(hk-1.0/3.0) * 255.0)),
		A: 255,
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// interactiveGradientBar is a horizontal gradient bar that can be clicked or dragged
// to pick a normalized value in [0, 1] (e.g., Hue or Brightness/Lightness).
type interactiveGradientBar struct {
	widget.BaseWidget
	img      *canvas.Image
	marker   *canvas.Rectangle
	minSz    fyne.Size
	value    float64
	onChange func(v float64)
}

func newInteractiveGradientBar(minSz fyne.Size, onChange func(v float64)) *interactiveGradientBar {
	img := canvas.NewImageFromImage(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	img.FillMode = canvas.ImageFillStretch
	img.ScaleMode = canvas.ImageScaleFastest

	marker := canvas.NewRectangle(color.NRGBA{R: 255, G: 255, B: 255, A: 240})
	marker.StrokeColor = color.NRGBA{R: 20, G: 20, B: 20, A: 240}
	marker.StrokeWidth = 1.5
	marker.CornerRadius = 2

	b := &interactiveGradientBar{
		img:      img,
		marker:   marker,
		minSz:    minSz,
		onChange: onChange,
	}
	b.ExtendBaseWidget(b)
	return b
}

func (b *interactiveGradientBar) SetImage(src image.Image) {
	b.img.Image = src
	b.img.Refresh()
}

func (b *interactiveGradientBar) SetValue(v float64) {
	b.value = clamp01(v)
	b.Refresh()
}

func (b *interactiveGradientBar) pickAt(pos fyne.Position) {
	w := float64(b.Size().Width)
	if w <= 0 {
		return
	}
	v := clamp01(float64(pos.X) / w)
	b.value = v
	b.Refresh()
	if b.onChange != nil {
		b.onChange(v)
	}
}

func (b *interactiveGradientBar) Tapped(ev *fyne.PointEvent) {
	b.pickAt(ev.Position)
}

func (b *interactiveGradientBar) Dragged(ev *fyne.DragEvent) {
	b.pickAt(ev.Position)
}

func (b *interactiveGradientBar) DragEnd() {}

func (b *interactiveGradientBar) MinSize() fyne.Size {
	return b.minSz
}

func (b *interactiveGradientBar) CreateRenderer() fyne.WidgetRenderer {
	return &gradientBarRenderer{bar: b, objects: []fyne.CanvasObject{b.img, b.marker}}
}

type gradientBarRenderer struct {
	bar     *interactiveGradientBar
	objects []fyne.CanvasObject
}

func (r *gradientBarRenderer) Layout(sz fyne.Size) {
	r.bar.img.Move(fyne.NewPos(0, 0))
	r.bar.img.Resize(sz)

	const markerW float32 = 6
	x := float32(r.bar.value)*sz.Width - markerW/2
	if x < 0 {
		x = 0
	}
	if x > sz.Width-markerW {
		x = sz.Width - markerW
	}
	r.bar.marker.Move(fyne.NewPos(x, 0))
	r.bar.marker.Resize(fyne.NewSize(markerW, sz.Height))
}

func (r *gradientBarRenderer) MinSize() fyne.Size { return r.bar.minSz }

func (r *gradientBarRenderer) Refresh() {
	r.Layout(r.bar.Size())
	r.bar.img.Refresh()
	r.bar.marker.Refresh()
}

func (r *gradientBarRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *gradientBarRenderer) Destroy()                     {}

// interactiveSLPad is a 2D Saturation (X: 0..1) x Lightness (Y: 1..0) color plane.
type interactiveSLPad struct {
	widget.BaseWidget
	img      *canvas.Image
	ringOut  *canvas.Circle
	ringIn   *canvas.Circle
	minSz    fyne.Size
	sat      float64
	light    float64
	onChange func(s, l float64)
}

func newInteractiveSLPad(minSz fyne.Size, onChange func(s, l float64)) *interactiveSLPad {
	img := canvas.NewImageFromImage(image.NewNRGBA(image.Rect(0, 0, 1, 1)))
	img.FillMode = canvas.ImageFillStretch
	img.ScaleMode = canvas.ImageScaleFastest

	ringOut := canvas.NewCircle(color.Transparent)
	ringOut.StrokeColor = color.NRGBA{R: 15, G: 15, B: 15, A: 240}
	ringOut.StrokeWidth = 2

	ringIn := canvas.NewCircle(color.Transparent)
	ringIn.StrokeColor = color.NRGBA{R: 255, G: 255, B: 255, A: 245}
	ringIn.StrokeWidth = 1.5

	p := &interactiveSLPad{
		img:      img,
		ringOut:  ringOut,
		ringIn:   ringIn,
		minSz:    minSz,
		onChange: onChange,
	}
	p.ExtendBaseWidget(p)
	return p
}

func (p *interactiveSLPad) SetHue(h float64) {
	const w, hPx = 96, 64
	rgba := image.NewNRGBA(image.Rect(0, 0, w, hPx))
	for y := 0; y < hPx; y++ {
		l := 1.0 - float64(y)/float64(hPx-1)
		for x := 0; x < w; x++ {
			s := float64(x) / float64(w-1)
			rgba.SetNRGBA(x, y, hslToRGB(h, s, l))
		}
	}
	p.img.Image = rgba
	p.img.Refresh()
}

func (p *interactiveSLPad) SetSL(s, l float64) {
	p.sat = clamp01(s)
	p.light = clamp01(l)
	p.Refresh()
}

func (p *interactiveSLPad) pickAt(pos fyne.Position) {
	sz := p.Size()
	if sz.Width <= 0 || sz.Height <= 0 {
		return
	}
	s := clamp01(float64(pos.X) / float64(sz.Width))
	l := clamp01(1.0 - float64(pos.Y)/float64(sz.Height))
	p.sat = s
	p.light = l
	p.Refresh()
	if p.onChange != nil {
		p.onChange(s, l)
	}
}

func (p *interactiveSLPad) Tapped(ev *fyne.PointEvent) { p.pickAt(ev.Position) }
func (p *interactiveSLPad) Dragged(ev *fyne.DragEvent) { p.pickAt(ev.Position) }
func (p *interactiveSLPad) DragEnd()                   {}
func (p *interactiveSLPad) MinSize() fyne.Size         { return p.minSz }

func (p *interactiveSLPad) CreateRenderer() fyne.WidgetRenderer {
	return &slPadRenderer{pad: p, objects: []fyne.CanvasObject{p.img, p.ringOut, p.ringIn}}
}

type slPadRenderer struct {
	pad     *interactiveSLPad
	objects []fyne.CanvasObject
}

func (r *slPadRenderer) Layout(sz fyne.Size) {
	r.pad.img.Move(fyne.NewPos(0, 0))
	r.pad.img.Resize(sz)

	cx := float32(r.pad.sat) * sz.Width
	cy := float32(1.0-r.pad.light) * sz.Height
	const outR float32 = 7
	const inR float32 = 5
	r.pad.ringOut.Move(fyne.NewPos(cx-outR, cy-outR))
	r.pad.ringOut.Resize(fyne.NewSize(outR*2, outR*2))
	r.pad.ringIn.Move(fyne.NewPos(cx-inR, cy-inR))
	r.pad.ringIn.Resize(fyne.NewSize(inR*2, inR*2))
}

func (r *slPadRenderer) MinSize() fyne.Size { return r.pad.minSz }

func (r *slPadRenderer) Refresh() {
	r.Layout(r.pad.Size())
	r.pad.img.Refresh()
	r.pad.ringOut.Refresh()
	r.pad.ringIn.Refresh()
}

func (r *slPadRenderer) Objects() []fyne.CanvasObject { return r.objects }
func (r *slPadRenderer) Destroy()                     {}

func buildHueGradientImage() image.Image {
	const w, h = 180, 1
	rgba := image.NewNRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		hue := (float64(x) / float64(w-1)) * 360.0
		rgba.SetNRGBA(x, 0, hslToRGB(hue, 1.0, 0.5))
	}
	return rgba
}

func buildBrightnessGradientImage(h, s float64) image.Image {
	const w, hPx = 180, 1
	rgba := image.NewNRGBA(image.Rect(0, 0, w, hPx))
	for x := 0; x < w; x++ {
		l := float64(x) / float64(w-1)
		rgba.SetNRGBA(x, 0, hslToRGB(h, s, l))
	}
	return rgba
}

// colorPickerDialogState holds live state for the custom color picker with a dedicated brightness bar.
type colorPickerDialogState struct {
	hue            float64
	sat            float64
	light          float64
	syncing        bool
	slPad          *interactiveSLPad
	hueBar         *interactiveGradientBar
	brightBar      *interactiveGradientBar
	brightSlider   *widget.Slider
	brightValLabel *widget.Label
	hueValLabel    *widget.Label
	previewAfter   *canvas.Rectangle
	hexEntry       *imeEntry
}

func (st *colorPickerDialogState) currentColor() color.NRGBA {
	return hslToRGB(st.hue, st.sat, st.light)
}

func (st *colorPickerDialogState) currentHex() string {
	c := st.currentColor()
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func (st *colorPickerDialogState) refreshUI(updateHexEntry bool) {
	st.syncing = true
	defer func() { st.syncing = false }()

	st.slPad.SetHue(st.hue)
	st.slPad.SetSL(st.sat, st.light)
	st.hueBar.SetValue(st.hue / 360.0)
	st.brightBar.SetImage(buildBrightnessGradientImage(st.hue, st.sat))
	st.brightBar.SetValue(st.light)
	st.brightSlider.SetValue(math.Round(st.light * 100.0))

	st.hueValLabel.SetText(fmt.Sprintf("%d°", int(math.Round(st.hue))))
	st.brightValLabel.SetText(fmt.Sprintf("%d%%", int(math.Round(st.light*100.0))))

	c := st.currentColor()
	st.previewAfter.FillColor = c
	st.previewAfter.Refresh()

	if updateHexEntry {
		st.hexEntry.SetText(st.currentHex())
	}
}

func buildColorPickerDialog(w fyne.Window, initial color.NRGBA, onPicked func(c color.NRGBA)) (dialog.Dialog, *colorPickerDialogState) {
	h, s, l := rgbToHSL(initial)
	st := &colorPickerDialogState{
		hue:   h,
		sat:   s,
		light: l,
	}

	previewBefore := canvas.NewRectangle(initial)
	previewBefore.CornerRadius = 5
	previewBefore.StrokeColor = color.NRGBA{R: 140, G: 156, B: 172, A: 200}
	previewBefore.StrokeWidth = 1
	previewBefore.SetMinSize(fyne.NewSize(52, 34))

	st.previewAfter = canvas.NewRectangle(initial)
	st.previewAfter.CornerRadius = 5
	st.previewAfter.StrokeColor = color.NRGBA{R: 140, G: 156, B: 172, A: 200}
	st.previewAfter.StrokeWidth = 1
	st.previewAfter.SetMinSize(fyne.NewSize(96, 34))

	st.hexEntry = newASCIIEntry(w)
	st.hexEntry.SetPlaceHolder("#RRGGBB")
	st.hexEntry.SetText(st.currentHex())

	st.hueValLabel = widget.NewLabel("0°")
	st.brightValLabel = widget.NewLabel("50%")

	st.slPad = newInteractiveSLPad(fyne.NewSize(340, 150), func(ns, nl float64) {
		if st.syncing {
			return
		}
		st.sat = ns
		st.light = nl
		st.refreshUI(true)
	})

	st.hueBar = newInteractiveGradientBar(fyne.NewSize(340, 22), func(v float64) {
		if st.syncing {
			return
		}
		st.hue = v * 360.0
		st.refreshUI(true)
	})
	st.hueBar.SetImage(buildHueGradientImage())

	st.brightBar = newInteractiveGradientBar(fyne.NewSize(340, 24), func(v float64) {
		if st.syncing {
			return
		}
		st.light = v
		st.refreshUI(true)
	})

	st.brightSlider = widget.NewSlider(0, 100)
	st.brightSlider.Step = 1
	st.brightSlider.OnChanged = func(v float64) {
		if st.syncing {
			return
		}
		st.light = clamp01(v / 100.0)
		st.refreshUI(true)
	}

	st.hexEntry.OnChanged = func(raw string) {
		if st.syncing {
			return
		}
		cleaned := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "#"))
		if len(cleaned) != 6 && len(cleaned) != 3 {
			return
		}
		parsed := parseUIHexColor(raw, color.NRGBA{A: 0})
		if parsed.A == 0 {
			return
		}
		nh, ns, nl := rgbToHSL(parsed)
		// Preserve current hue when picking a pure gray/white/black so the palette stays predictable.
		if ns > 0 {
			st.hue = nh
		}
		st.sat = ns
		st.light = nl
		st.refreshUI(false)
	}

	// Quick preset color swatches (clicking sets base color, then user can fine-tune brightness!)
	presetHexes := []string{
		"#FFFFFF", "#CBD5E1", "#64748B", "#1E293B", "#0F172A", "#000000",
		"#EF4444", "#F97316", "#F59E0B", "#22C55E", "#128876", "#06B6D4",
		"#3B82F6", "#6366F1", "#A855F7", "#EC4899", "#66C0F4", "#A4D007",
	}
	presetBtns := make([]fyne.CanvasObject, 0, len(presetHexes))
	for _, ph := range presetHexes {
		c := parseUIHexColor(ph, color.NRGBA{A: 255})
		btn := newColorSwatchButton(c, func() {
			nh, ns, nl := rgbToHSL(c)
			if ns > 0 {
				st.hue = nh
			}
			st.sat = ns
			st.light = nl
			st.refreshUI(true)
		})
		btn.rect.SetMinSize(fyne.NewSize(26, 22))
		presetBtns = append(presetBtns, btn)
	}
	presetGrid := container.NewGridWithColumns(9, presetBtns...)

	st.refreshUI(true)

	topPreview := container.NewBorder(
		nil, nil,
		container.NewHBox(
			widget.NewLabel("元:"), previewBefore,
			widget.NewLabel("→ 選択中:"), st.previewAfter,
		),
		nil,
		st.hexEntry,
	)

	hueHeader := container.NewBorder(nil, nil, widget.NewLabel("色相 (Hue)"), st.hueValLabel)
	brightHeader := container.NewBorder(
		nil, nil,
		widget.NewLabel("明るさ (暗 ◀ ─ ▶ 明)"),
		st.brightValLabel,
	)

	content := container.NewVBox(
		topPreview,
		widget.NewSeparator(),
		st.slPad,
		hueHeader,
		st.hueBar,
		brightHeader,
		st.brightBar,
		st.brightSlider,
		widget.NewSeparator(),
		container.NewHBox(widget.NewLabel("プリセット色"), layout.NewSpacer()),
		presetGrid,
	)

	d := dialog.NewCustomConfirm("カラー選択", "決定", "キャンセル", content, func(ok bool) {
		if ok && onPicked != nil {
			onPicked(st.currentColor())
		}
	}, w)
	d.Resize(fyne.NewSize(420, 520))
	return d, st
}

func showColorPickerDialog(w fyne.Window, initial color.NRGBA, onPicked func(c color.NRGBA)) {
	d, _ := buildColorPickerDialog(w, initial, onPicked)
	d.Show()
}
