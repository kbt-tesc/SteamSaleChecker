package showcase

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	OverflowClip  = "clip"
	OverflowInset = "inset"

	ThumbFitCover = "cover"     // 枠いっぱいに拡大 (はみ出しカット)
	ThumbFitWidth = "fit_width" // サムネイル幅に合わせて縮小 (全体表示)

	PriceModePlain  = "plain"
	PriceModeSlash  = "slash"
	PriceModeStrike = "strike"

	BadgePosTop    = "top"
	BadgePosBottom = "bottom"
	BadgePosLeft   = "left"
	BadgePosRight  = "right"
)

// TextStyle controls font family, size, line height, and text color for one text role.
type TextStyle struct {
	FontName   string  `json:"font_name"`
	FontSize   float64 `json:"font_size"`
	LineHeight float64 `json:"line_height"`
	Color      string  `json:"color"`
}

// PriceStyle controls how original or sale prices are drawn inside a game card.
type PriceStyle struct {
	DisplayMode string `json:"display_mode"` // "plain", "slash", "strike"
	BgColor     string `json:"bg_color"`
	TextColor   string `json:"text_color"`
	Bold        bool   `json:"bold"`
}

// BadgeLabels lets the user customize the display text of each preset status badge (e.g. "最安値" -> "最安").
type BadgeLabels struct {
	Japanese    string `json:"japanese"`
	Lowest      string `json:"lowest"`
	NewLow      string `json:"new_low"`
	Controller  string `json:"controller"`
	VR          string `json:"vr"`
	EarlyAccess string `json:"early_access"`
}

// DefaultBadgeLabels returns the default Japanese labels for preset status badges.
func DefaultBadgeLabels() BadgeLabels {
	return BadgeLabels{
		Japanese:    "日本語対応",
		Lowest:      "最安値",
		NewLow:      "最安更新",
		Controller:  "コントローラー対応",
		VR:          "VR対応",
		EarlyAccess: "早期アクセス",
	}
}

// BadgeColors lets the user customize the background HEX color of each status badge category.
type BadgeColors struct {
	Japanese    string `json:"japanese"`
	Lowest      string `json:"lowest"`
	NewLow      string `json:"new_low"`
	Controller  string `json:"controller"`
	VR          string `json:"vr"`
	EarlyAccess string `json:"early_access"`
	Custom      string `json:"custom"`
}

// DefaultBadgeColors returns the default background HEX colors for status badges.
func DefaultBadgeColors() BadgeColors {
	return BadgeColors{
		Japanese:    "#D6661C",
		Lowest:      "#128876",
		NewLow:      "#C47000",
		Controller:  "#2563BE",
		VR:          "#7642CC",
		EarlyAccess: "#0E84C2",
		Custom:      "#48586A",
	}
}

// BadgeHidden stores per-category hide flags (false = shown by default, backwards-compatible with saved lists).
type BadgeHidden struct {
	Japanese    bool `json:"japanese,omitempty"`
	Lowest      bool `json:"lowest,omitempty"`
	NewLow      bool `json:"new_low,omitempty"`
	Controller  bool `json:"controller,omitempty"`
	VR          bool `json:"vr,omitempty"`
	EarlyAccess bool `json:"early_access,omitempty"`
	Custom      bool `json:"custom,omitempty"`
}

// BadgeStyle controls status tag pills (e.g. 日本語対応, 最安値, 価格更新, コントローラー対応).
type BadgeStyle struct {
	PosV         string      `json:"pos_v"` // "top" or "bottom"
	PosH         string      `json:"pos_h"` // "left" or "right"
	FontName     string      `json:"font_name"`
	FontSize     float64     `json:"font_size"`
	CornerRadius int         `json:"corner_radius"`
	StartPadX    int         `json:"start_pad_x"`
	StartPadY    int         `json:"start_pad_y"`
	Gap          int         `json:"gap"`
	Labels       BadgeLabels `json:"labels"`
	Colors       BadgeColors `json:"colors"`
	Hidden       BadgeHidden `json:"hidden"`
}

// SheetStyle stores every visual customization option for a showcase image sheet.
type SheetStyle struct {
	Columns        int    `json:"columns"`
	CardWidth      int    `json:"card_width"`
	CardHeight     int    `json:"card_height"`
	OuterPadding   int    `json:"outer_padding"`
	OuterBgColor   string `json:"outer_bg_color"`
	GridGapX       int    `json:"grid_gap_x"`
	GridGapY       int    `json:"grid_gap_y"`
	CardBgColor    string `json:"card_bg_color"`
	CardRadius     int    `json:"card_radius"`
	CardShadow     bool   `json:"card_shadow"`
	CardShadowBlur int    `json:"card_shadow_blur"`
	CardPadding    int    `json:"card_padding"`
	CornerOverflow string `json:"corner_overflow"` // "clip" or "inset"
	ThumbWidth     int    `json:"thumb_width"`
	ThumbFit       string `json:"thumb_fit"` // "cover" or "fit_width"
	ThumbTextGap   int    `json:"thumb_text_gap"`

	HeaderStyle TextStyle `json:"header_style"`
	TitleStyle  TextStyle `json:"title_style"`
	HeadingStyle TextStyle `json:"heading_style"`
	BodyStyle   TextStyle `json:"body_style"`

	OrigPriceStyle PriceStyle `json:"orig_price_style"`
	SalePriceStyle PriceStyle `json:"sale_price_style"`

	BadgeStyle BadgeStyle `json:"badge_style"`
}

// DefaultSheetStyle returns defaults closely matching the crisp 3-column Steam sale showcase sheet.
func DefaultSheetStyle() SheetStyle {
	return SheetStyle{
		Columns:        3,
		CardWidth:      560,
		CardHeight:     148,
		OuterPadding:   24,
		OuterBgColor:   "#0B1219",
		GridGapX:       14,
		GridGapY:       12,
		CardBgColor:    "#15202B",
		CardRadius:     10,
		CardShadow:     true,
		CardShadowBlur: 8,
		CardPadding:    0,
		CornerOverflow: OverflowClip,
		ThumbWidth:     188,
		ThumbFit:       ThumbFitCover,
		ThumbTextGap:   10,
		HeaderStyle: TextStyle{
			FontName:   DefaultBoldFontName,
			FontSize:   34,
			LineHeight: 42,
			Color:      "#FFFFFF",
		},
		TitleStyle: TextStyle{
			FontName:   DefaultBoldFontName,
			FontSize:   17,
			LineHeight: 22,
			Color:      "#FFFFFF",
		},
		HeadingStyle: TextStyle{
			FontName:   DefaultBoldFontName,
			FontSize:   16,
			LineHeight: 21,
			Color:      "#F2C94C",
		},
		BodyStyle: TextStyle{
			FontName:   DefaultRegularFontName,
			FontSize:   12,
			LineHeight: 16,
			Color:      "#D8E2EC",
		},
		OrigPriceStyle: PriceStyle{
			DisplayMode: PriceModeSlash,
			BgColor:     "#8A94A0",
			TextColor:   "#111827",
			Bold:        true,
		},
		SalePriceStyle: PriceStyle{
			DisplayMode: PriceModePlain,
			BgColor:     "#4C6B22",
			TextColor:   "#FFFFFF",
			Bold:        true,
		},
		BadgeStyle: BadgeStyle{
			PosV:         BadgePosTop,
			PosH:         BadgePosRight,
			FontName:     DefaultBoldFontName,
			FontSize:     11,
			CornerRadius: 5,
			StartPadX:    8,
			StartPadY:    6,
			Gap:          5,
			Labels:       DefaultBadgeLabels(),
			Colors:       DefaultBadgeColors(),
		},
	}
}

// Normalize clamps and fills sensible defaults for any missing/invalid fields.
func (s *SheetStyle) Normalize() {
	def := DefaultSheetStyle()
	if s.Columns < 1 {
		s.Columns = 1
	}
	if s.Columns > 6 {
		s.Columns = 6
	}
	if s.CardWidth < 320 {
		s.CardWidth = def.CardWidth
	}
	if s.CardHeight < 100 {
		s.CardHeight = def.CardHeight
	}
	if s.OuterPadding < 0 {
		s.OuterPadding = 0
	}
	if strings.TrimSpace(s.OuterBgColor) == "" {
		s.OuterBgColor = def.OuterBgColor
	}
	if s.GridGapX < 0 {
		s.GridGapX = 0
	}
	if s.GridGapY < 0 {
		s.GridGapY = 0
	}
	if strings.TrimSpace(s.CardBgColor) == "" {
		s.CardBgColor = def.CardBgColor
	}
	if s.CardRadius < 0 {
		s.CardRadius = 0
	}
	if s.CardShadowBlur < 0 {
		s.CardShadowBlur = 0
	}
	if s.CardPadding < 0 {
		s.CardPadding = 0
	}
	if s.CornerOverflow != OverflowClip && s.CornerOverflow != OverflowInset {
		s.CornerOverflow = OverflowClip
	}
	if s.ThumbWidth < 80 {
		s.ThumbWidth = def.ThumbWidth
	}
	if s.ThumbFit != ThumbFitCover && s.ThumbFit != ThumbFitWidth {
		s.ThumbFit = def.ThumbFit
	}
	if s.ThumbTextGap < 0 {
		s.ThumbTextGap = 0
	}

	normalizeTextStyle(&s.HeaderStyle, def.HeaderStyle)
	normalizeTextStyle(&s.TitleStyle, def.TitleStyle)
	normalizeTextStyle(&s.HeadingStyle, def.HeadingStyle)
	normalizeTextStyle(&s.BodyStyle, def.BodyStyle)

	normalizePriceStyle(&s.OrigPriceStyle, def.OrigPriceStyle)
	normalizePriceStyle(&s.SalePriceStyle, def.SalePriceStyle)

	if s.BadgeStyle.PosV != BadgePosTop && s.BadgeStyle.PosV != BadgePosBottom {
		s.BadgeStyle.PosV = def.BadgeStyle.PosV
	}
	if s.BadgeStyle.PosH != BadgePosLeft && s.BadgeStyle.PosH != BadgePosRight {
		s.BadgeStyle.PosH = def.BadgeStyle.PosH
	}
	if strings.TrimSpace(s.BadgeStyle.FontName) == "" {
		s.BadgeStyle.FontName = def.BadgeStyle.FontName
	}
	if s.BadgeStyle.FontSize <= 0 {
		s.BadgeStyle.FontSize = def.BadgeStyle.FontSize
	}
	if s.BadgeStyle.CornerRadius < 0 {
		s.BadgeStyle.CornerRadius = 0
	}
	if s.BadgeStyle.StartPadX < 0 {
		s.BadgeStyle.StartPadX = 0
	}
	if s.BadgeStyle.StartPadY < 0 {
		s.BadgeStyle.StartPadY = 0
	}
	if s.BadgeStyle.Gap < 0 {
		s.BadgeStyle.Gap = 0
	}
	defLbl := DefaultBadgeLabels()
	if strings.TrimSpace(s.BadgeStyle.Labels.Japanese) == "" {
		s.BadgeStyle.Labels.Japanese = defLbl.Japanese
	}
	if strings.TrimSpace(s.BadgeStyle.Labels.Lowest) == "" {
		s.BadgeStyle.Labels.Lowest = defLbl.Lowest
	}
	if strings.TrimSpace(s.BadgeStyle.Labels.NewLow) == "" {
		s.BadgeStyle.Labels.NewLow = defLbl.NewLow
	}
	if strings.TrimSpace(s.BadgeStyle.Labels.Controller) == "" {
		s.BadgeStyle.Labels.Controller = defLbl.Controller
	}
	if strings.TrimSpace(s.BadgeStyle.Labels.VR) == "" {
		s.BadgeStyle.Labels.VR = defLbl.VR
	}
	if strings.TrimSpace(s.BadgeStyle.Labels.EarlyAccess) == "" {
		s.BadgeStyle.Labels.EarlyAccess = defLbl.EarlyAccess
	}
	defCol := DefaultBadgeColors()
	if strings.TrimSpace(s.BadgeStyle.Colors.Japanese) == "" {
		s.BadgeStyle.Colors.Japanese = defCol.Japanese
	}
	if strings.TrimSpace(s.BadgeStyle.Colors.Lowest) == "" {
		s.BadgeStyle.Colors.Lowest = defCol.Lowest
	}
	if strings.TrimSpace(s.BadgeStyle.Colors.NewLow) == "" {
		s.BadgeStyle.Colors.NewLow = defCol.NewLow
	}
	if strings.TrimSpace(s.BadgeStyle.Colors.Controller) == "" {
		s.BadgeStyle.Colors.Controller = defCol.Controller
	}
	if strings.TrimSpace(s.BadgeStyle.Colors.VR) == "" {
		s.BadgeStyle.Colors.VR = defCol.VR
	}
	if strings.TrimSpace(s.BadgeStyle.Colors.EarlyAccess) == "" {
		s.BadgeStyle.Colors.EarlyAccess = defCol.EarlyAccess
	}
	if strings.TrimSpace(s.BadgeStyle.Colors.Custom) == "" {
		s.BadgeStyle.Colors.Custom = defCol.Custom
	}
}

func normalizeTextStyle(ts *TextStyle, def TextStyle) {
	if strings.TrimSpace(ts.FontName) == "" {
		ts.FontName = def.FontName
	}
	if ts.FontSize <= 0 {
		ts.FontSize = def.FontSize
	}
	if ts.LineHeight <= 0 {
		ts.LineHeight = ts.FontSize * 1.3
	}
	if strings.TrimSpace(ts.Color) == "" {
		ts.Color = def.Color
	}
}

func normalizePriceStyle(ps *PriceStyle, def PriceStyle) {
	if ps.DisplayMode != PriceModePlain && ps.DisplayMode != PriceModeSlash && ps.DisplayMode != PriceModeStrike {
		ps.DisplayMode = def.DisplayMode
	}
	if strings.TrimSpace(ps.BgColor) == "" {
		ps.BgColor = def.BgColor
	}
	if strings.TrimSpace(ps.TextColor) == "" {
		ps.TextColor = def.TextColor
	}
}

// ListItem represents one game card inside a named showcase list.
type ListItem struct {
	AppID           int       `json:"appid"`
	Title           string    `json:"title"`
	ThumbURL        string    `json:"thumb_url"`
	PrimaryTags     [2]string `json:"primary_tags"`
	OriginalPrice   string    `json:"original_price"`
	SalePrice       string    `json:"sale_price"`
	DiscountPercent int       `json:"discount_percent"`
	Headline        string    `json:"headline"`
	Body            string    `json:"body"`
	Badges          []string  `json:"badges"`
}

// NamedList holds a user-created game showcase list and its full visual style settings.
type NamedList struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	SheetTitle      string     `json:"sheet_title"`
	AllowDuplicates bool       `json:"allow_duplicates"`
	Items           []ListItem `json:"items"`
	Style           SheetStyle `json:"style"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// LastActivityTime returns the most recent timestamp between UpdatedAt and CreatedAt.
func (l *NamedList) LastActivityTime() time.Time {
	if !l.UpdatedAt.IsZero() && (l.CreatedAt.IsZero() || !l.UpdatedAt.Before(l.CreatedAt)) {
		return l.UpdatedAt
	}
	return l.CreatedAt
}

// AddItem adds item to the list. When AllowDuplicates is false (default), an existing entry
// with the same AppID (>0) is updated in place; when true, a new independent entry is appended.
// Returns (index, replacedExisting).
func (l *NamedList) AddItem(item ListItem) (int, bool) {
	if !l.AllowDuplicates && item.AppID > 0 {
		for i := range l.Items {
			if l.Items[i].AppID == item.AppID {
				l.Items[i] = item
				return i, true
			}
		}
	}
	l.Items = append(l.Items, item)
	return len(l.Items) - 1, false
}

// DisplaySheetTitle returns the header text drawn at the top of the sheet.
func (l *NamedList) DisplaySheetTitle() string {
	if strings.TrimSpace(l.SheetTitle) != "" {
		return strings.TrimSpace(l.SheetTitle)
	}
	return strings.TrimSpace(l.Name)
}

// Store holds all persisted named showcase lists in data/lists.json.
type Store struct {
	Lists []*NamedList `json:"lists"`
}

// RecentListIndices returns up to limit indices into s.Lists ordered by most recent
// UpdatedAt / CreatedAt descending.
func (s *Store) RecentListIndices(limit int) []int {
	if s == nil || len(s.Lists) == 0 || limit <= 0 {
		return nil
	}
	idxs := make([]int, 0, len(s.Lists))
	for i, l := range s.Lists {
		if l != nil {
			idxs = append(idxs, i)
		}
	}
	sort.SliceStable(idxs, func(a, b int) bool {
		ta := s.Lists[idxs[a]].LastActivityTime()
		tb := s.Lists[idxs[b]].LastActivityTime()
		if !ta.Equal(tb) {
			return ta.After(tb)
		}
		return idxs[a] > idxs[b]
	})
	if len(idxs) > limit {
		idxs = idxs[:limit]
	}
	return idxs
}

// NewNamedList creates a new empty NamedList with default styles.
func NewNamedList(name string) *NamedList {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "新しいセールリスト"
	}
	now := time.Now()
	return &NamedList{
		ID:         fmt.Sprintf("list-%d", now.UnixNano()),
		Name:       name,
		SheetTitle: name,
		Items:      []ListItem{},
		Style:      DefaultSheetStyle(),
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

// LoadStore reads data/lists.json; returns an empty Store if the file does not exist.
func LoadStore(path string) (*Store, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Store{}, nil
		}
		return nil, err
	}
	var st Store
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	for _, l := range st.Lists {
		if l != nil {
			l.Style.Normalize()
			if l.CreatedAt.IsZero() && !l.UpdatedAt.IsZero() {
				l.CreatedAt = l.UpdatedAt
			}
			if l.UpdatedAt.IsZero() && !l.CreatedAt.IsZero() {
				l.UpdatedAt = l.CreatedAt
			}
			for i := range l.Items {
				l.Items[i].Title = unescapeHTMLText(l.Items[i].Title)
				l.Items[i].PrimaryTags[0] = unescapeHTMLText(l.Items[i].PrimaryTags[0])
				l.Items[i].PrimaryTags[1] = unescapeHTMLText(l.Items[i].PrimaryTags[1])
				l.Items[i].Headline = unescapeHTMLText(l.Items[i].Headline)
				l.Items[i].Body = unescapeHTMLText(l.Items[i].Body)
				for j := range l.Items[i].Badges {
					l.Items[i].Badges[j] = unescapeHTMLText(l.Items[i].Badges[j])
				}
			}
		}
	}
	return &st, nil
}

func unescapeHTMLText(s string) string {
	if s == "" || !strings.Contains(s, "&") {
		return s
	}
	for i := 0; i < 2; i++ {
		next := html.UnescapeString(s)
		if next == s {
			break
		}
		s = next
	}
	return s
}

// SaveStore writes data/lists.json neatly formatted.
func SaveStore(path string, st *Store) error {
	if st == nil {
		st = &Store{}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// SampleItems returns 6 realistic Japanese sample game entries for instant live style preview.
func SampleItems() []ListItem {
	return []ListItem{
		{
			AppID:           1245620,
			Title:           "ELDEN RING",
			PrimaryTags:     [2]string{"ソウルライク", "オープンワールド"},
			OriginalPrice:   "¥9,240",
			SalePrice:       "¥5,544",
			DiscountPercent: 40,
			Headline:        "広大な狭間の地を駆ける傑作アクションRPG",
			Body:            "フロム・ソフトウェアが贈るオープンワールドの金字塔。自由な探索と歯ごたえある強敵との戦いが極上の達成感を生み出す名作。",
			Badges:          []string{"日本語対応", "最安値", "コントローラー対応"},
		},
		{
			AppID:           2161700,
			Title:           "ペルソナ3 リロード",
			PrimaryTags:     [2]string{"JRPG", "ターン制"},
			OriginalPrice:   "¥9,680",
			SalePrice:       "¥4,840",
			DiscountPercent: 50,
			Headline:        "生まれ変わった名作RPGの決定版",
			Body:            "現代の最新グラフィックと快適なUIで蘇った学園ジュブナイルRPG。新規ボイスやサイドエピソードも充実し、初めてでも遊びやすい。",
			Badges:          []string{"日本語対応", "最安更新"},
		},
		{
			AppID:           753640,
			Title:           "Outer Wilds",
			PrimaryTags:     [2]string{"探索", "ミステリー"},
			OriginalPrice:   "¥3,250",
			SalePrice:       "¥1,625",
			DiscountPercent: 50,
			Headline:        "タイムループの謎を解き明かす宇宙探索",
			Body:            "22分で終わる太陽系を何度も巡り、古代文明の痕跡を辿る唯一無二のアドベンチャー。知識だけが増えていく体験は一生モノ。",
			Badges:          []string{"日本語対応", "コントローラー対応"},
		},
		{
			AppID:           620980,
			Title:           "Beat Saber",
			PrimaryTags:     [2]string{"VR", "リズム"},
			OriginalPrice:   "¥3,100",
			SalePrice:       "¥2,325",
			DiscountPercent: 25,
			Headline:        "音楽に合わせてノーツを斬る爽快VRリズム",
			Body:            "直感的な操作と高い没入感でVRゲームの定番となったリズムアクション。全身を使ってプレイする爽快感が抜群。",
			Badges:          []string{"VR対応", "最安値"},
		},
		{
			AppID:           2622380,
			Title:           "都市伝説解体センター",
			PrimaryTags:     [2]string{"ミステリー", "ドット絵"},
			OriginalPrice:   "¥1,980",
			SalePrice:       "¥1,386",
			DiscountPercent: 30,
			Headline:        "都市伝説の真実を探っていく怪異ADV",
			Body:            "呪物や怪異の調査を行う解体センターの新人として、SNS調査と現場探索で事件の真相に迫る話題のミステリーアドベンチャー。",
			Badges:          []string{"日本語対応", "最安更新"},
		},
		{
			AppID:           892970,
			Title:           "Valheim",
			PrimaryTags:     [2]string{"サバイバル", "クラフト"},
			OriginalPrice:   "¥2,050",
			SalePrice:       "¥1,025",
			DiscountPercent: 50,
			Headline:        "仲間と拠点を開拓する北欧サバイバル",
			Body:            "最大10人の協力プレイに対応した北欧神話世界のオープンワールドサバイバル。建築・航海・ボス攻略まで長く遊べる定番作。",
			Badges:          []string{"日本語対応", "コントローラー対応"},
		},
	}
}
