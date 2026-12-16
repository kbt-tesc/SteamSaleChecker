package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
)

// JapaneseTheme provides a Steam-inspired dark/light desktop theme with safe .ttf/.otf loading
// and Fyne v2.8's built-in Windows CJK system font fallback.
type JapaneseTheme struct {
	base        fyne.Theme
	regularFont fyne.Resource
	boldFont    fyne.Resource
	dark        bool
}

var _ fyne.Theme = (*JapaneseTheme)(nil)

// NewJapaneseTheme initializes the Steam-inspired desktop theme (defaulting to Dark mode).
func NewJapaneseTheme() *JapaneseTheme {
	return NewJapaneseThemeWithMode(true)
}

// NewJapaneseThemeWithMode initializes the theme in dark (true) or light (false) mode.
func NewJapaneseThemeWithMode(dark bool) *JapaneseTheme {
	t := &JapaneseTheme{
		base: theme.DefaultTheme(),
		dark: dark,
	}

	// Allow explicit override via FYNE_FONT (only single-face .ttf/.otf, never .ttc)
	if envFont := os.Getenv("FYNE_FONT"); envFont != "" {
		if res := loadSingleFaceFont(envFont); res != nil {
			t.regularFont = res
			t.boldFont = res
			return t
		}
	}

	localCandidates := []string{
		filepath.Join("assets", "fonts", "NotoSansJP-Regular.ttf"),
		filepath.Join("assets", "fonts", "BIZUDPGothic-Regular.ttf"),
	}
	for _, p := range localCandidates {
		if res := loadSingleFaceFont(p); res != nil {
			t.regularFont = res
			t.boldFont = res
			return t
		}
	}

	return t
}

// IsDark returns whether the theme is currently using the Steam dark palette.
func (t *JapaneseTheme) IsDark() bool {
	return t.dark
}

// SetDark switches between Steam Dark and Light palettes.
func (t *JapaneseTheme) SetDark(dark bool) {
	t.dark = dark
}

func loadSingleFaceFont(path string) fyne.Resource {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".ttf" && ext != ".otf" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil || len(b) == 0 {
		return nil
	}
	return fyne.NewStaticResource(filepath.Base(path), b)
}

func (t *JapaneseTheme) Color(name fyne.ThemeColorName, _ fyne.ThemeVariant) color.Color {
	if t.dark {
		switch name {
		case theme.ColorNameBackground:
			return color.NRGBA{R: 21, G: 28, B: 36, A: 255} // #151C24
		case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
			return color.NRGBA{R: 29, G: 39, B: 51, A: 255} // #1D2733
		case theme.ColorNameInputBackground:
			return color.NRGBA{R: 15, G: 21, B: 28, A: 255} // #0F151C
		case theme.ColorNameInputBorder:
			return color.NRGBA{R: 52, G: 72, B: 94, A: 255}
		case theme.ColorNameButton:
			return color.NRGBA{R: 38, G: 54, B: 73, A: 255} // #263649
		case theme.ColorNameDisabledButton:
			return color.NRGBA{R: 28, G: 38, B: 50, A: 255}
		case theme.ColorNameHover:
			return color.NRGBA{R: 48, G: 72, B: 98, A: 255}
		case theme.ColorNameSelection:
			return color.NRGBA{R: 42, G: 71, B: 94, A: 255} // #2A475E
		case theme.ColorNameFocus:
			return color.NRGBA{R: 102, G: 192, B: 244, A: 180} // #66C0F4
		case theme.ColorNamePrimary:
			return color.NRGBA{R: 26, G: 159, B: 255, A: 255} // #1A9FFF
		case theme.ColorNameForeground:
			return color.NRGBA{R: 232, G: 239, B: 247, A: 255}
		case theme.ColorNameForegroundOnPrimary:
			return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		case theme.ColorNamePlaceHolder:
			return color.NRGBA{R: 138, G: 156, B: 176, A: 255}
		case theme.ColorNameDisabled:
			return color.NRGBA{R: 98, G: 112, B: 128, A: 255}
		case theme.ColorNameSeparator:
			return color.NRGBA{R: 40, G: 56, B: 74, A: 255}
		case theme.ColorNameScrollBar:
			return color.NRGBA{R: 64, G: 92, B: 122, A: 200}
		case theme.ColorNameWarning:
			return color.NRGBA{R: 245, G: 184, B: 65, A: 255}
		}
		return t.base.Color(name, theme.VariantDark)
	}

	switch name {
	case theme.ColorNameBackground:
		return color.NRGBA{R: 242, G: 245, B: 249, A: 255}
	case theme.ColorNameOverlayBackground, theme.ColorNameMenuBackground:
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	case theme.ColorNameInputBackground:
		return color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	case theme.ColorNameButton:
		return color.NRGBA{R: 226, G: 233, B: 242, A: 255}
	case theme.ColorNameHover:
		return color.NRGBA{R: 210, G: 223, B: 238, A: 255}
	case theme.ColorNameSelection:
		return color.NRGBA{R: 203, G: 224, B: 245, A: 255}
	case theme.ColorNamePrimary:
		return color.NRGBA{R: 10, G: 120, B: 204, A: 255}
	case theme.ColorNameForeground:
		return color.NRGBA{R: 27, G: 38, B: 50, A: 255}
	case theme.ColorNamePlaceHolder:
		return color.NRGBA{R: 100, G: 116, B: 139, A: 255}
	case theme.ColorNameSeparator:
		return color.NRGBA{R: 212, G: 222, B: 233, A: 255}
	case theme.ColorNameWarning:
		return color.NRGBA{R: 194, G: 104, B: 0, A: 255}
	}
	return t.base.Color(name, theme.VariantLight)
}

func (t *JapaneseTheme) Icon(name fyne.ThemeIconName) fyne.Resource {
	return t.base.Icon(name)
}

func (t *JapaneseTheme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 13
	case theme.SizeNameSubHeadingText:
		return 17
	case theme.SizeNameHeadingText:
		return 21
	case theme.SizeNamePadding:
		return 5
	case theme.SizeNameInnerPadding:
		return 8
	default:
		return t.base.Size(name)
	}
}

func (t *JapaneseTheme) Font(style fyne.TextStyle) fyne.Resource {
	if style.Bold && t.boldFont != nil {
		return t.boldFont
	}
	if t.regularFont != nil {
		return t.regularFont
	}
	return t.base.Font(style)
}
