package steam

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

const appDetailsEndpoint = "https://store.steampowered.com/api/appdetails"

// DescBlockKind categorizes structured blocks extracted from Steam's about_the_game HTML.
type DescBlockKind string

const (
	DescBlockHeading    DescBlockKind = "heading"
	DescBlockSubHeading DescBlockKind = "subheading"
	DescBlockQuote      DescBlockKind = "quote"
	DescBlockText       DescBlockKind = "text"
	DescBlockBullet     DescBlockKind = "bullet"
)

// DescBlock represents one clean paragraph, heading, or bullet item from a Steam store page.
type DescBlock struct {
	Kind DescBlockKind
	Text string
}

// ScreenshotItem holds both preview thumbnail and full-resolution screenshot URLs.
type ScreenshotItem struct {
	ThumbURL string
	FullURL  string
}

// MovieItem represents a Steam store trailer / video.
type MovieItem struct {
	ID           int
	Name         string
	ThumbnailURL string
	HLSURL       string
	MP4URL       string
}

// AppDetails holds rich on-demand store page data fetched from store.steampowered.com/api/appdetails.
type AppDetails struct {
	AppID            int
	SupportsJapanese bool
	AboutBlocks      []DescBlock
	Screenshots      []ScreenshotItem
	Movies           []MovieItem
}

const maxCachedAppDetails = 80

var (
	detailsCacheMu    sync.RWMutex
	detailsCache      = make(map[int]*AppDetails)
	detailsCacheOrder []int
)

// CachedAppDetails returns cached AppDetails for appID if previously fetched.
func (c *Client) CachedAppDetails(appID int) (*AppDetails, bool) {
	detailsCacheMu.RLock()
	defer detailsCacheMu.RUnlock()
	d, ok := detailsCache[appID]
	return d, ok
}

// FetchAppDetails fetches and caches full Steam store page description, high-res screenshots, and trailers.
func (c *Client) FetchAppDetails(ctx context.Context, appID int) (*AppDetails, error) {
	if appID <= 0 {
		return nil, fmt.Errorf("invalid appID")
	}

	detailsCacheMu.RLock()
	if cached, ok := detailsCache[appID]; ok {
		detailsCacheMu.RUnlock()
		return cached, nil
	}
	detailsCacheMu.RUnlock()

	u := fmt.Sprintf("%s?appids=%d&l=japanese&cc=jp", appDetailsEndpoint, appID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SteamSaleChecker/0.1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return nil, fmt.Errorf("appdetails returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var raw map[string]struct {
		Success bool `json:"success"`
		Data    struct {
			AboutTheGame        string `json:"about_the_game"`
			DetailedDescription string `json:"detailed_description"`
			ShortDescription    string `json:"short_description"`
			SupportedLanguages  string `json:"supported_languages"`
			Screenshots         []struct {
				PathThumbnail string `json:"path_thumbnail"`
				PathFull      string `json:"path_full"`
			} `json:"screenshots"`
			Movies []struct {
				ID        int    `json:"id"`
				Name      string `json:"name"`
				Thumbnail string `json:"thumbnail"`
				HLSH264   string `json:"hls_h264"`
				MP4       struct {
					Max string `json:"max"`
					P48 string `json:"480"`
				} `json:"mp4"`
			} `json:"movies"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode appdetails: %w", err)
	}

	entry, ok := raw[strconv.Itoa(appID)]
	if !ok || !entry.Success {
		return nil, fmt.Errorf("appdetails unavailable for app %d", appID)
	}

	rawHTML := entry.Data.AboutTheGame
	if strings.TrimSpace(rawHTML) == "" {
		rawHTML = entry.Data.DetailedDescription
	}
	if strings.TrimSpace(rawHTML) == "" {
		rawHTML = entry.Data.ShortDescription
	}

	shots := make([]ScreenshotItem, 0, len(entry.Data.Screenshots))
	for _, s := range entry.Data.Screenshots {
		if s.PathFull == "" && s.PathThumbnail == "" {
			continue
		}
		full := s.PathFull
		if full == "" {
			full = s.PathThumbnail
		}
		thumb := s.PathThumbnail
		if thumb == "" {
			thumb = full
		}
		shots = append(shots, ScreenshotItem{ThumbURL: thumb, FullURL: full})
	}

	movies := make([]MovieItem, 0, len(entry.Data.Movies))
	for _, m := range entry.Data.Movies {
		mp4 := m.MP4.Max
		if mp4 == "" {
			mp4 = m.MP4.P48
		}
		if m.HLSH264 == "" && mp4 == "" {
			continue
		}
		movies = append(movies, MovieItem{
			ID:           m.ID,
			Name:         unescapeSteamText(m.Name),
			ThumbnailURL: m.Thumbnail,
			HLSURL:       m.HLSH264,
			MP4URL:       mp4,
		})
	}

	langLower := strings.ToLower(entry.Data.SupportedLanguages)
	supportsJP := strings.Contains(entry.Data.SupportedLanguages, "日本語") || strings.Contains(langLower, "japanese")

	details := &AppDetails{
		AppID:            appID,
		SupportsJapanese: supportsJP,
		AboutBlocks:      ParseSteamHTMLBlocks(rawHTML),
		Screenshots:      shots,
		Movies:           movies,
	}

	detailsCacheMu.Lock()
	if _, exists := detailsCache[appID]; !exists {
		detailsCacheOrder = append(detailsCacheOrder, appID)
		for len(detailsCacheOrder) > maxCachedAppDetails {
			evict := detailsCacheOrder[0]
			detailsCacheOrder = detailsCacheOrder[1:]
			delete(detailsCache, evict)
		}
		if cap(detailsCacheOrder) > maxCachedAppDetails*2 {
			trimmed := make([]int, len(detailsCacheOrder))
			copy(trimmed, detailsCacheOrder)
			detailsCacheOrder = trimmed
		}
	}
	detailsCache[appID] = details
	detailsCacheMu.Unlock()

	return details, nil
}

var (
	reStripEmbeds  = regexp.MustCompile(`(?is)<(script|style|video|iframe|object)[^>]*>.*?</(script|style|video|iframe|object)>`)
	reImgTag       = regexp.MustCompile(`(?is)<img[^>]*>`)
	reHeadingTag   = regexp.MustCompile(`(?is)<h[1-6][^>]*>(.*?)</h[1-6]>`)
	reBBTagDiv     = regexp.MustCompile(`(?is)<(?:div|span)[^>]*class="[^"]*bb_tag[^"]*"[^>]*>(.*?)</(?:div|span)>`)
	reQuoteTag     = regexp.MustCompile(`(?is)<blockquote[^>]*>(.*?)</blockquote>`)
	reListItemTag  = regexp.MustCompile(`(?is)<li[^>]*>(.*?)</li>`)
	reStrongLine   = regexp.MustCompile(`(?is)(?:^|<br\s*/?>|<p[^>]*>|\n)\s*<(?:strong|b)[^>]*>(.*?)</(?:strong|b)>\s*(?:$|</p>|<br\s*/?>|\n)`)
	reBrTag        = regexp.MustCompile(`(?i)<br\s*/?>`)
	reBlockEnd     = regexp.MustCompile(`(?i)</?(p|div|ul|ol|tr|table|hr)[^>]*>`)
	reAnyTag       = regexp.MustCompile(`(?is)<[^>]+>`)
	reMultiSpace   = regexp.MustCompile(`[ \t\x{2003}\x{2002}\x{00a0}]+`)
	reAllCapsHead  = regexp.MustCompile(`^[A-Z0-9][A-Z0-9 :\-&/!?]{2,32}$`)
)

// ParseSteamHTMLBlocks converts Steam store HTML (about_the_game / detailed_description)
// into clean, structured headings, subheadings, quotes, paragraphs, and bullet items.
func ParseSteamHTMLBlocks(rawHTML string) []DescBlock {
	if strings.TrimSpace(rawHTML) == "" {
		return nil
	}

	s := strings.ReplaceAll(rawHTML, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = reStripEmbeds.ReplaceAllString(s, "\n")
	s = reImgTag.ReplaceAllString(s, "\n")

	// Mark explicit HTML headings (h1-h6 and Steam's bb_tag class).
	markHeading := func(re *regexp.Regexp, src string) string {
		return re.ReplaceAllStringFunc(src, func(match string) string {
			sub := re.FindStringSubmatch(match)
			if len(sub) < 2 {
				return "\n"
			}
			inner := cleanInlineHTML(sub[1])
			if inner == "" {
				return "\n"
			}
			return "\n__HEADING__" + inner + "\n"
		})
	}
	s = markHeading(reHeadingTag, s)
	s = markHeading(reBBTagDiv, s)

	// Mark blockquotes.
	s = reQuoteTag.ReplaceAllStringFunc(s, func(match string) string {
		sub := reQuoteTag.FindStringSubmatch(match)
		if len(sub) < 2 {
			return "\n"
		}
		inner := cleanInlineHTML(sub[1])
		if inner == "" {
			return "\n"
		}
		return "\n__QUOTE__" + inner + "\n"
	})

	// Mark list items.
	s = reListItemTag.ReplaceAllStringFunc(s, func(match string) string {
		sub := reListItemTag.FindStringSubmatch(match)
		if len(sub) < 2 {
			return "\n"
		}
		inner := cleanInlineHTML(sub[1])
		if inner == "" {
			return "\n"
		}
		return "\n__BULLET__" + inner + "\n"
	})

	// Mark standalone <strong>...</strong> / <b>...</b> lines as subheadings (very common on Japanese Steam pages).
	for i := 0; i < 3; i++ {
		next := reStrongLine.ReplaceAllStringFunc(s, func(match string) string {
			sub := reStrongLine.FindStringSubmatch(match)
			if len(sub) < 2 {
				return match
			}
			inner := cleanInlineHTML(sub[1])
			if inner == "" {
				return "\n"
			}
			if len([]rune(inner)) <= 45 {
				return "\n__SUBHEADING__" + inner + "\n"
			}
			return "\n" + inner + "\n"
		})
		if next == s {
			break
		}
		s = next
	}

	s = reBrTag.ReplaceAllString(s, "\n")
	s = reBlockEnd.ReplaceAllString(s, "\n")
	s = reAnyTag.ReplaceAllString(s, "")
	s = unescapeSteamText(s)

	lines := strings.Split(s, "\n")
	blocks := make([]DescBlock, 0, len(lines))
	var curPara []string

	flushPara := func() {
		if len(curPara) == 0 {
			return
		}
		joined := strings.TrimSpace(strings.Join(curPara, "\n"))
		if joined != "" {
			blocks = append(blocks, DescBlock{Kind: DescBlockText, Text: joined})
		}
		curPara = nil
	}

	for _, rawLine := range lines {
		line := strings.TrimSpace(reMultiSpace.ReplaceAllString(rawLine, " "))
		if line == "" {
			flushPara()
			continue
		}
		if strings.HasPrefix(line, "__HEADING__") {
			flushPara()
			if txt := strings.TrimSpace(strings.TrimPrefix(line, "__HEADING__")); txt != "" {
				blocks = append(blocks, DescBlock{Kind: DescBlockHeading, Text: txt})
			}
			continue
		}
		if strings.HasPrefix(line, "__SUBHEADING__") {
			flushPara()
			if txt := strings.TrimSpace(strings.TrimPrefix(line, "__SUBHEADING__")); txt != "" {
				blocks = append(blocks, DescBlock{Kind: DescBlockSubHeading, Text: txt})
			}
			continue
		}
		if strings.HasPrefix(line, "__QUOTE__") {
			flushPara()
			if txt := strings.TrimSpace(strings.TrimPrefix(line, "__QUOTE__")); txt != "" {
				blocks = append(blocks, DescBlock{Kind: DescBlockQuote, Text: txt})
			}
			continue
		}
		if strings.HasPrefix(line, "__BULLET__") {
			flushPara()
			if txt := strings.TrimSpace(strings.TrimPrefix(line, "__BULLET__")); txt != "" {
				blocks = append(blocks, DescBlock{Kind: DescBlockBullet, Text: txt})
			}
			continue
		}

		// Detect common Japanese Steam plain-text heading patterns (e.g., ■見出し, 【商品概要】, STORY).
		if kind, cleaned := detectJapaneseHeadingLine(line); kind != "" {
			flushPara()
			blocks = append(blocks, DescBlock{Kind: kind, Text: cleaned})
			continue
		}

		curPara = append(curPara, line)
	}
	flushPara()

	return blocks
}

func detectJapaneseHeadingLine(line string) (DescBlockKind, string) {
	runes := []rune(line)
	n := len(runes)
	if n == 0 || n > 42 {
		return "", ""
	}
	// Bracketed section title: 【商品概要】, 【ストーリー】
	if runes[0] == '【' && runes[n-1] == '】' && n >= 3 {
		return DescBlockHeading, line
	}
	// Square/diamond Japanese heading marker: ■個性を極めた18ファイター, ◆特徴
	for _, prefix := range []string{"■", "◆", "▼", "●", "★", "□", "◇"} {
		if strings.HasPrefix(line, prefix) && !strings.HasSuffix(line, "。") {
			return DescBlockHeading, strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	// Short ALL-CAPS English heading: STORY, SYSTEM, GAMEPLAY
	if reAllCapsHead.MatchString(line) {
		return DescBlockHeading, line
	}
	// Short bullet-like subheading line (e.g. "・刺激に満ちた広大な世界") that doesn't end with sentence punctuation.
	if strings.HasPrefix(line, "・") && n >= 4 && n <= 32 && !strings.HasSuffix(line, "。") && !strings.HasSuffix(line, "！") {
		return DescBlockSubHeading, strings.TrimSpace(strings.TrimPrefix(line, "・"))
	}
	return "", ""
}

func cleanInlineHTML(s string) string {
	s = reBrTag.ReplaceAllString(s, " ")
	s = reAnyTag.ReplaceAllString(s, "")
	s = unescapeSteamText(s)
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
