package jpdev

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Origin represents the classified developer origin.
type Origin string

const (
	OriginJP      Origin = "JP"
	OriginForeign Origin = "FOREIGN"
	OriginUnknown Origin = "UNKNOWN"
)

// LabelJP returns a Japanese display label for Origin.
func (o Origin) LabelJP() string {
	switch o {
	case OriginJP:
		return "日本開発"
	case OriginForeign:
		return "海外開発"
	default:
		return "未判定"
	}
}

// Result contains the classification decision, short source tag, human-readable reason, and per-step trace.
type Result struct {
	Origin             Origin
	Source             string   // Short label: 手動設定 / 内蔵辞書 / Wikidata開発元 / Wikidata AppID / 文字種 / 未判定
	Reason             string   // Concise one-line summary shown in the game list
	Trace              []string // Detailed per-developer evaluation log shown in the detail panel
	HasJPPublisherNote bool     // true if developer is Foreign/Unknown but publisher is Japanese
}

// Classifier determines whether a Steam game's developer is Japanese or non-Japanese.
// IMPORTANT: Publishers are NEVER used as a positive signal for Japanese development.
type Classifier struct {
	mu                sync.RWMutex
	jpDevSet          map[string]bool
	jpDevCompact      map[string]bool
	foreignDevSet     map[string]bool
	foreignDevCompact map[string]bool
	jpPubSet          map[string]bool
	wikidata          *WikidataCache
	wdJPCompact       map[string]bool
	wdForeignCompact  map[string]bool
	overrides         map[string]Origin // normalized developer name -> Origin
	overrideCompact   map[string]Origin // compact key -> Origin
	overridePath      string
	wikidataPath      string
}

// NewClassifier initializes the classifier and loads any persisted overrides / Wikidata cache.
func NewClassifier(dataDir string) *Classifier {
	jpSet := buildJPDevSet()
	foreignSet := buildForeignDevSet()
	c := &Classifier{
		jpDevSet:          jpSet,
		jpDevCompact:      buildCompactSet(jpSet),
		foreignDevSet:     foreignSet,
		foreignDevCompact: buildCompactSet(foreignSet),
		jpPubSet:          buildJPPubSet(),
		overrides:         make(map[string]Origin),
		overrideCompact:   make(map[string]Origin),
		overridePath:      filepath.Join(dataDir, "overrides.json"),
		wikidataPath:      filepath.Join(dataDir, "wikidata_cache.json"),
	}
	c.loadOverrides()
	if wd, err := LoadWikidataCache(c.wikidataPath); err == nil {
		c.setWikidataLocked(wd)
	}
	return c
}

func (c *Classifier) setWikidataLocked(wd *WikidataCache) {
	c.wikidata = wd
	if wd != nil {
		c.wdJPCompact = buildCompactSet(wd.JPDevNames)
		c.wdForeignCompact = buildCompactSet(wd.ForeignDevNames)
	} else {
		c.wdJPCompact = nil
		c.wdForeignCompact = nil
	}
}

// SetWikidata updates and saves the Wikidata cache.
func (c *Classifier) SetWikidata(wd *WikidataCache) error {
	c.mu.Lock()
	c.setWikidataLocked(wd)
	c.mu.Unlock()
	return SaveWikidataCache(c.wikidataPath, wd)
}

// WikidataStats returns summary counts of the loaded Wikidata cache.
func (c *Classifier) WikidataStats() (jpApps, jpDevs, foreignDevs int, loaded bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.wikidata == nil {
		return 0, 0, 0, false
	}
	return len(c.wikidata.JPAppIDs), len(c.wikidata.JPDevNames), len(c.wikidata.ForeignDevNames), true
}

// SetOverride persists a user override for a developer name.
func (c *Classifier) SetOverride(devName string, origin Origin) error {
	norm := NormalizeName(devName)
	if norm == "" {
		return fmt.Errorf("empty developer name")
	}
	c.mu.Lock()
	if origin == OriginUnknown {
		delete(c.overrides, norm)
	} else {
		c.overrides[norm] = origin
	}
	c.rebuildOverrideCompactLocked()
	snapshot := make(map[string]Origin, len(c.overrides))
	for k, v := range c.overrides {
		snapshot[k] = v
	}
	c.mu.Unlock()

	if err := os.MkdirAll(filepath.Dir(c.overridePath), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(c.overridePath, b, 0o644)
}

func (c *Classifier) rebuildOverrideCompactLocked() {
	c.overrideCompact = make(map[string]Origin, len(c.overrides))
	for k, v := range c.overrides {
		if ck := CompactKey(k); ck != "" {
			c.overrideCompact[ck] = v
		}
	}
}

func (c *Classifier) loadOverrides() {
	b, err := os.ReadFile(c.overridePath)
	if err != nil {
		return
	}
	var m map[string]Origin
	if err := json.Unmarshal(b, &m); err == nil && m != nil {
		normalized := make(map[string]Origin, len(m))
		for k, v := range m {
			if nk := NormalizeName(k); nk != "" {
				normalized[nk] = v
			}
		}
		c.overrides = normalized
		c.rebuildOverrideCompactLocked()
	}
}

func matchDevSet(exact map[string]bool, compact map[string]bool, norm string) bool {
	if exact != nil && exact[norm] {
		return true
	}
	if compact != nil {
		if ck := CompactKey(norm); ck != "" && compact[ck] {
			return true
		}
	}
	return false
}

func (c *Classifier) lookupOverrideLocked(norm string) (Origin, bool) {
	if ov, ok := c.overrides[norm]; ok {
		return ov, true
	}
	if ck := CompactKey(norm); ck != "" {
		if ov, ok := c.overrideCompact[ck]; ok {
			return ov, true
		}
	}
	return "", false
}

// Classify evaluates strictly based on AppID (Wikidata developer-country match) and Developers list.
// Publishers are ONLY checked to annotate the "Japanese Publisher x Foreign Developer" case.
func (c *Classifier) Classify(appID int, developers, publishers []string) Result {
	c.mu.RLock()
	defer c.mu.RUnlock()

	hasJPPub := c.hasJapanesePublisherLocked(publishers)
	trace := make([]string, 0, len(developers)+2)

	if len(developers) == 0 {
		trace = append(trace, "開発元(developers)が空のため判定不能")
	}

	// 1. Check each developer (handling multi-dev / porting house co-credits).
	var firstForeignSource string
	var firstForeignReason string
	var hasNonPortingDev bool

	for _, rawDev := range developers {
		norm := NormalizeName(rawDev)
		if norm == "" {
			continue
		}

		// Layer 0: Manual user override has highest priority
		if ov, ok := c.lookupOverrideLocked(norm); ok {
			if ov == OriginJP {
				trace = append(trace, fmt.Sprintf("開発元 %q → 手動設定(日本)に一致", rawDev))
				return Result{
					Origin: OriginJP,
					Source: "手動設定",
					Reason: fmt.Sprintf("手動設定 (%s)", rawDev),
					Trace:  trace,
				}
			}
			if ov == OriginForeign {
				trace = append(trace, fmt.Sprintf("開発元 %q → 手動設定(海外)に一致", rawDev))
				return c.foreignResult("手動設定", fmt.Sprintf("手動設定 (%s)", rawDev), trace, hasJPPub, publishers)
			}
		}

		isPorting := knownPortingStudios[norm]
		if !isPorting {
			hasNonPortingDev = true
		} else {
			trace = append(trace, fmt.Sprintf("開発元 %q → 移植/ローカライズ協力スタジオ扱いのため後回し", rawDev))
		}

		// Layer 1: Builtin JP dictionary (exact + space/hyphen-insensitive compact match)
		if matchDevSet(c.jpDevSet, c.jpDevCompact, norm) {
			trace = append(trace, fmt.Sprintf("開発元 %q (正規化: %q) → 内蔵日本辞書に一致", rawDev, norm))
			return Result{
				Origin: OriginJP,
				Source: "内蔵辞書",
				Reason: fmt.Sprintf("内蔵辞書 (%s)", rawDev),
				Trace:  trace,
			}
		}

		// Layer 2: Builtin Foreign dictionary (ignore porting studios if another dev might be JP)
		if !isPorting && matchDevSet(c.foreignDevSet, c.foreignDevCompact, norm) {
			trace = append(trace, fmt.Sprintf("開発元 %q (正規化: %q) → 内蔵海外辞書に一致", rawDev, norm))
			if firstForeignReason == "" {
				firstForeignSource = "内蔵辞書"
				firstForeignReason = fmt.Sprintf("内蔵辞書 (%s)", rawDev)
			}
			continue
		}

		// Layer 3: Wikidata developer name match (exact + compact match)
		if c.wikidata != nil {
			if !isPorting && matchDevSet(c.wikidata.JPDevNames, c.wdJPCompact, norm) {
				trace = append(trace, fmt.Sprintf("開発元 %q (正規化: %q) → Wikidata日本開発元に一致", rawDev, norm))
				return Result{
					Origin: OriginJP,
					Source: "Wikidata開発元",
					Reason: fmt.Sprintf("Wikidata開発元 (%s)", rawDev),
					Trace:  trace,
				}
			}
			if !isPorting && matchDevSet(c.wikidata.ForeignDevNames, c.wdForeignCompact, norm) {
				trace = append(trace, fmt.Sprintf("開発元 %q (正規化: %q) → Wikidata海外開発元に一致", rawDev, norm))
				if firstForeignReason == "" {
					firstForeignSource = "Wikidata開発元"
					firstForeignReason = fmt.Sprintf("Wikidata開発元 (%s)", rawDev)
				}
				continue
			}
		}

		// Layer 4: Script heuristic on developer name
		if scriptOrigin, scriptSource, scriptReason := classifyByScript(rawDev); scriptOrigin == OriginJP {
			trace = append(trace, fmt.Sprintf("開発元 %q → %s", rawDev, scriptReason))
			return Result{
				Origin: OriginJP,
				Source: scriptSource,
				Reason: scriptReason,
				Trace:  trace,
			}
		} else if scriptOrigin == OriginForeign && !isPorting {
			trace = append(trace, fmt.Sprintf("開発元 %q → %s", rawDev, scriptReason))
			if firstForeignReason == "" {
				firstForeignSource = scriptSource
				firstForeignReason = scriptReason
			}
			continue
		}

		if !isPorting {
			trace = append(trace, fmt.Sprintf("開発元 %q (正規化: %q) → 辞書・Wikidata・文字種いずれも不一致", rawDev, norm))
		}
	}

	// Layer 3b: Wikidata AppID fallback (only when developers did not already confirm Foreign).
	if firstForeignReason == "" && c.wikidata != nil {
		if c.wikidata.ForeignAppIDs[appID] {
			wdDev := c.wikidata.ForeignAppDevs[appID]
			reason := "Wikidata AppID一致 (海外開発元)"
			if wdDev != "" {
				reason = fmt.Sprintf("Wikidata AppID一致 (海外開発元: %s)", wdDev)
			}
			trace = append(trace, fmt.Sprintf("AppID %d → %s", appID, reason))
			return c.foreignResult("Wikidata AppID", reason, trace, hasJPPub, publishers)
		}
		if c.wikidata.JPAppIDs[appID] {
			wdDev := c.wikidata.JPAppDevs[appID]
			reason := "Wikidata AppID一致 (日本開発元)"
			if wdDev != "" {
				reason = fmt.Sprintf("Wikidata AppID一致 (日本開発元: %s)", wdDev)
			}
			trace = append(trace, fmt.Sprintf("AppID %d → %s", appID, reason))
			return Result{
				Origin: OriginJP,
				Source: "Wikidata AppID",
				Reason: reason,
				Trace:  trace,
			}
		}
	}

	if firstForeignReason != "" {
		return c.foreignResult(firstForeignSource, firstForeignReason, trace, hasJPPub, publishers)
	}

	// If only porting studios were listed
	if !hasNonPortingDev && len(developers) > 0 {
		return c.foreignResult("移植スタジオ", fmt.Sprintf("移植スタジオ (%s)", developers[0]), trace, hasJPPub, publishers)
	}

	reason := "未判定 (開発元国籍データなし)"
	if hasJPPub {
		reason = "未判定 ※日本パブリッシャーだが開発元未確認"
		trace = append(trace, fmt.Sprintf("販売元 %q は日本パブリッシャーだが、開発元のみで判定するため未判定", strings.Join(publishers, ", ")))
	}
	return Result{
		Origin:             OriginUnknown,
		Source:             "未判定",
		Reason:             reason,
		Trace:              trace,
		HasJPPublisherNote: hasJPPub,
	}
}

func (c *Classifier) foreignResult(source, baseReason string, trace []string, hasJPPub bool, publishers []string) Result {
	if hasJPPub {
		trace = append(trace, fmt.Sprintf("販売元 %q は日本パブリッシャーだが、海外開発元のため除外対象", strings.Join(publishers, ", ")))
		return Result{
			Origin:             OriginForeign,
			Source:             source,
			Reason:             baseReason + " ※日本パブリッシャー経由・除外対象",
			Trace:              trace,
			HasJPPublisherNote: true,
		}
	}
	return Result{
		Origin: OriginForeign,
		Source: source,
		Reason: baseReason,
		Trace:  trace,
	}
}

func (c *Classifier) hasJapanesePublisherLocked(publishers []string) bool {
	for _, p := range publishers {
		norm := NormalizeName(p)
		if c.jpPubSet[norm] {
			return true
		}
		if o, _, _ := classifyByScript(p); o == OriginJP {
			return true
		}
	}
	return false
}

// classifyByScript inspects the developer name for Japanese-specific scripts while avoiding Chinese Hanzi false positives.
func classifyByScript(raw string) (Origin, string, string) {
	// 1. Japanese corporate / circle markers (unambiguously Japanese)
	jpMarkers := []string{"株式会社", "有限会社", "合同会社", "製作委員会", "制作委員会", "合資会社"}
	for _, m := range jpMarkers {
		if strings.Contains(raw, m) {
			return OriginJP, "日本法人表記", fmt.Sprintf("日本法人表記 (%s)", raw)
		}
	}

	// 2. Hiragana or Katakana (unique to Japanese; excludes Chinese/Korean studios)
	hasKana := false
	hasHangul := false
	for _, r := range raw {
		switch {
		case (r >= 0x3040 && r <= 0x309F) || // Hiragana
			(r >= 0x30A0 && r <= 0x30FF) || // Katakana
			(r >= 0xFF66 && r <= 0xFF9F): // Half-width Katakana
			hasKana = true
		case (r >= 0xAC00 && r <= 0xD7AF) || (r >= 0x1100 && r <= 0x11FF): // Hangul
			hasHangul = true
		}
	}
	if hasKana {
		return OriginJP, "日本語(かな)", fmt.Sprintf("開発元名に日本語(かな) (%s)", raw)
	}
	if hasHangul {
		return OriginForeign, "ハングル表記", fmt.Sprintf("開発元名にハングル (%s)", raw)
	}

	// 3. Explicit Chinese/Taiwanese studio suffixes (avoid Hanzi-only confusion)
	cnMarkers := []string{"工作室", "网络", "網路", "科技", "游戏", "遊戲", "软件", "軟件", "互娱", "互娛", "互動", "互动", "信息技术", "有限公司"}
	for _, m := range cnMarkers {
		if strings.Contains(raw, m) {
			return OriginForeign, "中華圏表記", fmt.Sprintf("中華圏スタジオ表記 (%s)", raw)
		}
	}

	// Kanji-only without kana or corporate markers stays Unknown to prevent Chinese false positives.
	return OriginUnknown, "", ""
}
