package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// imeEntry wraps widget.Entry to keep the Windows IME composition/candidate window
// aligned with the entry's text caret position.
type imeEntry struct {
	widget.Entry
	win fyne.Window
}

func newIMEEntry(w fyne.Window) *imeEntry {
	e := &imeEntry{win: w}
	e.ExtendBaseWidget(e)
	e.OnCursorChanged = func() {
		e.syncIMEPosition()
	}
	return e
}

func (e *imeEntry) FocusGained() {
	e.Entry.FocusGained()
	e.syncIMEPosition()
}

func (e *imeEntry) Tapped(ev *fyne.PointEvent) {
	e.Entry.Tapped(ev)
	e.syncIMEPosition()
}

func (e *imeEntry) TypedRune(r rune) {
	e.Entry.TypedRune(r)
	e.syncIMEPosition()
}

func (e *imeEntry) TypedKey(ev *fyne.KeyEvent) {
	e.Entry.TypedKey(ev)
	e.syncIMEPosition()
}

func (e *imeEntry) syncIMEPosition() {
	if e.win == nil {
		return
	}
	app := fyne.CurrentApp()
	if app == nil || app.Driver() == nil {
		return
	}

	pos := app.Driver().AbsolutePositionForObject(e)
	sz := e.Size()
	pad := theme.Padding()

	// Estimate horizontal caret offset from text before the cursor column.
	runes := []rune(e.Text)
	col := e.CursorColumn
	if col < 0 {
		col = 0
	}
	if col > len(runes) {
		col = len(runes)
	}
	prefix := string(runes[:col])
	textSize := theme.Size(theme.SizeNameText)
	measuredPrefix := fyne.MeasureText(prefix, textSize, e.TextStyle)
	prefixWidth := measuredPrefix.Width
	textHeight := fyne.MeasureText("あ", textSize, e.TextStyle).Height
	if textHeight <= 0 {
		textHeight = textSize
	}

	caretX := pos.X + pad*2 + prefixWidth
	maxX := pos.X + sz.Width - pad*2
	if maxX > pos.X && caretX > maxX {
		caretX = maxX
	}

	// Fyne renders single-line Entry text vertically centered inside sz.Height.
	caretTopY := pos.Y + pad
	if sz.Height > textHeight {
		caretTopY = pos.Y + (sz.Height-textHeight)/2 + 1
	}

	// Keep the candidate dropdown positioned cleanly below the bottom of the Entry box.
	excludeHeight := (pos.Y + sz.Height) - caretTopY
	if excludeHeight < textHeight {
		excludeHeight = textHeight
	}

	setWindowIMEPosition(e.win, fyne.NewPos(caretX, caretTopY), excludeHeight)
}
