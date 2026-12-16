package ui

import (
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

func TestJapaneseThemeLoadsFontAndRenders(t *testing.T) {
	th := NewJapaneseTheme()
	f := th.Font(fyne.TextStyle{})
	if f == nil || len(f.Content()) == 0 {
		t.Fatalf("expected font resource, got nil/empty")
	}
	t.Logf("Regular font resource: %s (%d bytes)", f.Name(), len(f.Content()))

	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(th)

	lbl := widget.NewLabel("モンスターハンターワイルズ ¥7,899 → ¥3,510 (-56%)")
	w := test.NewWindow(lbl)
	w.Resize(fyne.NewSize(460, 80))
	img := w.Canvas().Capture()
	if img == nil || img.Bounds().Empty() {
		t.Fatalf("failed to capture rendered Japanese label")
	}
	t.Logf("Rendered Japanese text cleanly: bounds=%v, minSize=%v", img.Bounds(), lbl.MinSize())
}
