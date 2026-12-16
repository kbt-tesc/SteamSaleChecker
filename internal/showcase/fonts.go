package showcase

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
)

const (
	DefaultRegularFontName = "メイリオ"
	DefaultBoldFontName    = "メイリオ Bold"
)

type fontSpec struct {
	DisplayName string
	Candidates  []string // relative filenames under Windows\Fonts or user fonts
	CollectionIdx int
}

var builtinFontSpecs = []fontSpec{
	{DisplayName: "メイリオ", Candidates: []string{"meiryo.ttc"}, CollectionIdx: 0},
	{DisplayName: "メイリオ Bold", Candidates: []string{"meiryob.ttc", "meiryo.ttc"}, CollectionIdx: 0},
	{DisplayName: "游ゴシック Medium", Candidates: []string{"YuGothM.ttc", "YuGothR.ttc"}, CollectionIdx: 0},
	{DisplayName: "游ゴシック Bold", Candidates: []string{"YuGothB.ttc", "YuGothM.ttc"}, CollectionIdx: 0},
	{DisplayName: "BIZ UDゴシック", Candidates: []string{"BIZ-UDGothicR.ttc"}, CollectionIdx: 0},
	{DisplayName: "BIZ UDゴシック Bold", Candidates: []string{"BIZ-UDGothicB.ttc", "BIZ-UDGothicR.ttc"}, CollectionIdx: 0},
	{DisplayName: "BIZ UD明朝", Candidates: []string{"BIZ-UDMinchoM.ttc"}, CollectionIdx: 0},
	{DisplayName: "游明朝", Candidates: []string{"yumin.ttf", "yumindb.ttf"}, CollectionIdx: 0},
	{DisplayName: "游明朝 Demibold", Candidates: []string{"yumindb.ttf", "yumin.ttf"}, CollectionIdx: 0},
	{DisplayName: "MS Pゴシック", Candidates: []string{"msgothic.ttc"}, CollectionIdx: 1},
	{DisplayName: "MS ゴシック", Candidates: []string{"msgothic.ttc"}, CollectionIdx: 0},
	{DisplayName: "MS 明朝", Candidates: []string{"msmincho.ttc"}, CollectionIdx: 0},
}

type loadedFontEntry struct {
	path  string
	index int
	font  *opentype.Font
}

var (
	fontCacheMu     sync.Mutex
	availableCache  []string
	specPathMap     map[string]loadedFontEntry
	parsedFontCache = make(map[string]*opentype.Font)
	faceCache       = make(map[string]font.Face)
)

func fontSearchDirs() []string {
	var dirs []string
	if winDir := os.Getenv("WINDIR"); winDir != "" {
		dirs = append(dirs, filepath.Join(winDir, "Fonts"))
	} else {
		dirs = append(dirs, `C:\Windows\Fonts`)
	}
	if localApp := os.Getenv("LOCALAPPDATA"); localApp != "" {
		dirs = append(dirs, filepath.Join(localApp, "Microsoft", "Windows", "Fonts"))
	}
	dirs = append(dirs, "/usr/share/fonts", "/System/Library/Fonts")
	return dirs
}

func initFontCatalogLocked() {
	if specPathMap != nil {
		return
	}
	specPathMap = make(map[string]loadedFontEntry)
	dirs := fontSearchDirs()

	for _, sp := range builtinFontSpecs {
		foundPath := ""
		for _, cand := range sp.Candidates {
			for _, dir := range dirs {
				p := filepath.Join(dir, cand)
				if info, err := os.Stat(p); err == nil && !info.IsDir() {
					foundPath = p
					break
				}
			}
			if foundPath != "" {
				break
			}
		}
		if foundPath != "" {
			availableCache = append(availableCache, sp.DisplayName)
			specPathMap[sp.DisplayName] = loadedFontEntry{
				path:  foundPath,
				index: sp.CollectionIdx,
			}
		}
	}

	if len(availableCache) == 0 {
		availableCache = []string{DefaultRegularFontName, DefaultBoldFontName}
	}
}

// AvailableFontNames returns the human-friendly Japanese font names detected on this system.
func AvailableFontNames() []string {
	fontCacheMu.Lock()
	defer fontCacheMu.Unlock()
	initFontCatalogLocked()
	out := make([]string, len(availableCache))
	copy(out, availableCache)
	return out
}

func loadOpenTypeFontLocked(path string, index int) (*opentype.Font, error) {
	key := fmt.Sprintf("%s#%d", path, index)
	if f, ok := parsedFontCache[key]; ok {
		return f, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	var f *opentype.Font
	if ext == ".ttc" || ext == ".otc" {
		col, err := opentype.ParseCollection(raw)
		if err != nil {
			return nil, err
		}
		if index >= col.NumFonts() {
			index = 0
		}
		f, err = col.Font(index)
		if err != nil {
			return nil, err
		}
	} else {
		f, err = opentype.Parse(raw)
		if err != nil {
			return nil, err
		}
	}
	parsedFontCache[key] = f
	return f, nil
}

// ResolveFontFace returns a cached font.Face for the given Japanese font name and pixel size.
// Falls back cleanly to another installed Japanese font or basicfont if unavailable.
func ResolveFontFace(fontName string, sizePx float64) font.Face {
	if sizePx < 6 {
		sizePx = 6
	}
	fontCacheMu.Lock()
	defer fontCacheMu.Unlock()
	initFontCatalogLocked()

	cacheKey := fmt.Sprintf("%s|%.1f", fontName, sizePx)
	if fc, ok := faceCache[cacheKey]; ok {
		return fc
	}

	entry, ok := specPathMap[fontName]
	if !ok {
		// Fall back to first available installed Japanese font.
		for _, name := range availableCache {
			if e, exists := specPathMap[name]; exists {
				entry = e
				ok = true
				break
			}
		}
	}

	if ok && entry.path != "" {
		otFont, err := loadOpenTypeFontLocked(entry.path, entry.index)
		if err == nil && otFont != nil {
			fc, err := opentype.NewFace(otFont, &opentype.FaceOptions{
				Size:    sizePx,
				DPI:     72,
				Hinting: font.HintingFull,
			})
			if err == nil {
				faceCache[cacheKey] = fc
				return fc
			}
		}
	}
	return basicfont.Face7x13
}
