package ui

import (
	"strings"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
)

func TestWrapJapaneseLinesKinsokuAndMixedEnglish(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	a.Settings().SetTheme(NewJapaneseTheme())

	sample := "「How to Fish」は最大4人まで遊べる、物理演算ベースの釣りシミュレーターゲーム！ある日お酒を楽しみながらボートを走らせていたあなたは、ひょんなことから小さな島へ漂着してしまう。"
	lines := WrapJapaneseLines(sample, 320, 13.5, fyne.TextStyle{})
	if len(lines) < 2 {
		t.Fatalf("expected text to wrap into multiple lines at 320px, got %d: %v", len(lines), lines)
	}

	// Must NOT break prematurely right after "「How to" like Fyne's default TextWrapWord does.
	if len([]rune(lines[0])) < 14 {
		t.Fatalf("first line wrapped too early (broken Japanese wrapping): %q (all=%v)", lines[0], lines)
	}

	// Verify Japanese kinsoku rules on every wrapped line.
	for i, ln := range lines {
		runes := []rune(ln)
		if len(runes) == 0 {
			continue
		}
		if i > 0 && isNoLineStart(runes[0]) {
			t.Errorf("line %d starts with prohibited character %q: %q", i, runes[0], ln)
		}
		if i < len(lines)-1 && isNoLineEnd(runes[len(runes)-1]) {
			t.Errorf("line %d ends with prohibited opening bracket %q: %q", i, runes[len(runes)-1], ln)
		}
	}

	// Verify no characters were lost during wrapping.
	rejoined := strings.Join(lines, "")
	origNoSpace := strings.ReplaceAll(sample, " ", "")
	rejoinedNoSpace := strings.ReplaceAll(rejoined, " ", "")
	if origNoSpace != rejoinedNoSpace {
		t.Fatalf("wrapped text lost characters:\norig=%s\ngot =%s", origNoSpace, rejoinedNoSpace)
	}
}
