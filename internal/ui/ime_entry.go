package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type imeInputMode int

const (
	imeModeAuto imeInputMode = iota
	imeModeJapanese
	imeModeASCII
)

// imeEntry wraps widget.Entry to keep the Windows IME composition/candidate window
// aligned pixel-accurately with Fyne's Entry.CursorPosition() and automatically switch
// between Japanese Hiragana and half-width ASCII input modes on focus.
type imeEntry struct {
	widget.Entry
	win     fyne.Window
	mode    imeInputMode
	focused bool
}

func newIMEEntry(w fyne.Window) *imeEntry {
	return newIMEEntryWithMode(w, imeModeJapanese, false)
}

func newMultiLineIMEEntry(w fyne.Window) *imeEntry {
	return newIMEEntryWithMode(w, imeModeJapanese, true)
}

func newASCIIEntry(w fyne.Window) *imeEntry {
	return newIMEEntryWithMode(w, imeModeASCII, false)
}

func newIMEEntryWithMode(w fyne.Window, mode imeInputMode, multiLine bool) *imeEntry {
	e := &imeEntry{
		win:  w,
		mode: mode,
	}
	if multiLine {
		e.MultiLine = true
		e.Wrapping = fyne.TextWrapBreak
	}
	e.ExtendBaseWidget(e)
	e.OnCursorChanged = func() {
		if e.focused {
			e.syncIMEPosition()
		}
	}
	return e
}

func (e *imeEntry) FocusGained() {
	e.focused = true
	e.Entry.FocusGained()
	setWindowIMEMode(e.win, e.mode)
	e.syncIMEPosition()
}

func (e *imeEntry) FocusLost() {
	e.focused = false
	e.Entry.FocusLost()
}

func (e *imeEntry) Tapped(ev *fyne.PointEvent) {
	e.Entry.Tapped(ev)
	if e.focused {
		e.syncIMEPosition()
	}
}

func (e *imeEntry) TypedRune(r rune) {
	e.Entry.TypedRune(r)
	if e.focused {
		e.syncIMEPosition()
	}
}

func (e *imeEntry) TypedKey(ev *fyne.KeyEvent) {
	e.Entry.TypedKey(ev)
	if e.focused {
		e.syncIMEPosition()
	}
}

func (e *imeEntry) syncIMEPosition() {
	if e.win == nil || !e.focused {
		return
	}
	app := fyne.CurrentApp()
	if app == nil || app.Driver() == nil {
		return
	}

	pos := app.Driver().AbsolutePositionForObject(e)
	sz := e.Size()
	pad := theme.Padding()
	textSize := theme.Size(theme.SizeNameText)
	textHeight := fyne.MeasureText("あ", textSize, e.TextStyle).Height
	if textHeight <= 0 {
		textHeight = textSize
	}

	// Use Fyne's exact computed caret position relative to the Entry.
	cur := e.CursorPosition()
	if cur.X < pad {
		cur.X = pad
	}
	if sz.Width > pad*2 && cur.X > sz.Width-pad*2 {
		cur.X = sz.Width - pad*2
	}

	var caretTopY float32
	var excludeHeight float32
	if e.MultiLine {
		relY := cur.Y
		if relY < pad {
			relY = pad
		}
		maxRelY := sz.Height - textHeight - pad
		if maxRelY > pad && relY > maxRelY {
			relY = maxRelY
		}
		caretTopY = pos.Y + relY
		excludeHeight = textHeight + pad
	} else {
		// Single-line Entry aligns vertically with CursorPosition().Y or vertical center.
		relY := cur.Y
		if sz.Height > textHeight && (relY <= 0 || relY > sz.Height-textHeight) {
			relY = (sz.Height - textHeight) / 2
		}
		caretTopY = pos.Y + relY
		excludeHeight = (pos.Y + sz.Height) - caretTopY
		if excludeHeight < textHeight {
			excludeHeight = textHeight
		}
	}

	setWindowIMEPosition(e.win, fyne.NewPos(pos.X+cur.X, caretTopY), excludeHeight)
}

// imeSelectEntry wraps widget.SelectEntry (dropdown + free text input) with Japanese IME
// mode switching and pixel-accurate caret positioning.
type imeSelectEntry struct {
	widget.SelectEntry
	win     fyne.Window
	focused bool
}

func newIMESelectEntry(w fyne.Window, options []string) *imeSelectEntry {
	e := &imeSelectEntry{win: w}
	e.SetOptions(options)
	e.Wrapping = fyne.TextWrap(fyne.TextTruncateClip)
	e.ExtendBaseWidget(e)
	e.OnCursorChanged = func() {
		if e.focused {
			e.syncIMEPosition()
		}
	}
	return e
}

func (e *imeSelectEntry) FocusGained() {
	e.focused = true
	e.SelectEntry.FocusGained()
	setWindowIMEMode(e.win, imeModeJapanese)
	e.syncIMEPosition()
}

func (e *imeSelectEntry) FocusLost() {
	e.focused = false
	e.SelectEntry.FocusLost()
}

func (e *imeSelectEntry) Tapped(ev *fyne.PointEvent) {
	e.SelectEntry.Tapped(ev)
	if e.focused {
		e.syncIMEPosition()
	}
}

func (e *imeSelectEntry) TypedRune(r rune) {
	e.SelectEntry.TypedRune(r)
	if e.focused {
		e.syncIMEPosition()
	}
}

func (e *imeSelectEntry) TypedKey(ev *fyne.KeyEvent) {
	e.SelectEntry.TypedKey(ev)
	if e.focused {
		e.syncIMEPosition()
	}
}

func (e *imeSelectEntry) syncIMEPosition() {
	if e.win == nil || !e.focused {
		return
	}
	app := fyne.CurrentApp()
	if app == nil || app.Driver() == nil {
		return
	}
	pos := app.Driver().AbsolutePositionForObject(e)
	sz := e.Size()
	pad := theme.Padding()
	textSize := theme.Size(theme.SizeNameText)
	textHeight := fyne.MeasureText("あ", textSize, e.TextStyle).Height
	if textHeight <= 0 {
		textHeight = textSize
	}

	cur := e.CursorPosition()
	if cur.X < pad {
		cur.X = pad
	}
	if sz.Width > pad*2 && cur.X > sz.Width-pad*2 {
		cur.X = sz.Width - pad*2
	}
	relY := cur.Y
	if sz.Height > textHeight && (relY <= 0 || relY > sz.Height-textHeight) {
		relY = (sz.Height - textHeight) / 2
	}
	caretTopY := pos.Y + relY
	excludeHeight := (pos.Y + sz.Height) - caretTopY
	if excludeHeight < textHeight {
		excludeHeight = textHeight
	}
	setWindowIMEPosition(e.win, fyne.NewPos(pos.X+cur.X, caretTopY), excludeHeight)
}
