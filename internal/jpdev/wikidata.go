package jpdev

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const wikidataSPARQLEndpoint = "https://query.wikidata.org/sparql"

// WikidataCache stores Japanese/Foreign Steam AppIDs and developer names fetched from Wikidata.
type WikidataCache struct {
	UpdatedAt       time.Time       `json:"updated_at"`
	JPAppIDs        map[int]bool    `json:"jp_app_ids"`
	JPAppDevs       map[int]string  `json:"jp_app_devs,omitempty"`
	ForeignAppIDs   map[int]bool    `json:"foreign_app_ids,omitempty"`
	ForeignAppDevs  map[int]string  `json:"foreign_app_devs,omitempty"`
	JPDevNames      map[string]bool `json:"jp_dev_names"`
	ForeignDevNames map[string]bool `json:"foreign_dev_names"`
}

// LoadWikidataCache loads the local JSON cache if it exists.
func LoadWikidataCache(path string) (*WikidataCache, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c WikidataCache
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	if c.JPAppIDs == nil {
		c.JPAppIDs = map[int]bool{}
	}
	if c.JPAppDevs == nil {
		c.JPAppDevs = map[int]string{}
	}
	if c.ForeignAppIDs == nil {
		c.ForeignAppIDs = map[int]bool{}
	}
	if c.ForeignAppDevs == nil {
		c.ForeignAppDevs = map[int]string{}
	}
	if c.JPDevNames == nil {
		c.JPDevNames = map[string]bool{}
	}
	if c.ForeignDevNames == nil {
		c.ForeignDevNames = map[string]bool{}
	}
	return &c, nil
}

// SaveWikidataCache writes the cache to disk.
func SaveWikidataCache(path string, c *WikidataCache) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// SyncWikidata queries Wikidata SPARQL for Japanese-developed Steam games, Japanese developer names,
// and Foreign developer names (both companies via P17 and individual developers via P27).
func SyncWikidata(ctx context.Context) (*WikidataCache, error) {
	client := &http.Client{Timeout: 45 * time.Second}

	cache := &WikidataCache{
		UpdatedAt:       time.Now(),
		JPAppIDs:        make(map[int]bool),
		JPAppDevs:       make(map[int]string),
		ForeignAppIDs:   make(map[int]bool),
		ForeignAppDevs:  make(map[int]string),
		JPDevNames:      make(map[string]bool),
		ForeignDevNames: make(map[string]bool),
	}

	// Query 1: Japanese-developed Steam games (strictly via P178 developer -> P17 Japan Q17).
	// Excludes games that also list a non-Japanese developer (company P17 or human P27)
	// unless the game's own country of origin (P495) is Japan (e.g., Japanese game with overseas porting studio).
	qJP := `SELECT DISTINCT ?steamId ?devLabelEn ?devLabelJa ?originJP WHERE {
  ?game wdt:P1733 ?steamId .
  ?game wdt:P178 ?dev .
  ?dev wdt:P17 wd:Q17 .
  OPTIONAL { ?dev rdfs:label ?devLabelEn FILTER(LANG(?devLabelEn) = "en") }
  OPTIONAL { ?dev rdfs:label ?devLabelJa FILTER(LANG(?devLabelJa) = "ja") }
  BIND(EXISTS { ?game wdt:P495 wd:Q17 } AS ?originJP)
  FILTER(
    ?originJP ||
    NOT EXISTS {
      ?game wdt:P178 ?otherDev .
      { ?otherDev wdt:P17 ?oc } UNION { ?otherDev wdt:P27 ?oc }
      FILTER(?oc != wd:Q17)
    }
  )
}`
	rowsJP, err := runSPARQL(ctx, client, qJP)
	if err != nil {
		return nil, fmt.Errorf("wikidata JP query: %w", err)
	}
	for _, r := range rowsJP {
		enRaw := strings.TrimSpace(r["devLabelEn"])
		jaRaw := strings.TrimSpace(r["devLabelJa"])
		enNorm := NormalizeName(enRaw)
		jaNorm := NormalizeName(jaRaw)

		// Skip localization/porting-only houses (e.g., 8-4) so they never pollute JP dev/app lists.
		if knownPortingStudios[enNorm] || knownPortingStudios[jaNorm] {
			continue
		}

		if enNorm != "" {
			cache.JPDevNames[enNorm] = true
		}
		if jaNorm != "" {
			cache.JPDevNames[jaNorm] = true
		}
		if idStr := r["steamId"]; idStr != "" {
			if id, err := strconv.Atoi(idStr); err == nil && id > 0 {
				cache.JPAppIDs[id] = true
				devDisp := enRaw
				if devDisp == "" {
					devDisp = jaRaw
				}
				if devDisp != "" && cache.JPAppDevs[id] == "" {
					cache.JPAppDevs[id] = devDisp
				}
			}
		}
	}

	// Query 2: Foreign video game developer companies (Q210167) whose country is NOT Japan.
	ctxForeign, cancelForeign := context.WithTimeout(ctx, 18*time.Second)
	defer cancelForeign()
	qForeign := `SELECT DISTINCT ?devLabelEn WHERE {
  ?dev wdt:P31 wd:Q210167 .
  ?dev wdt:P17 ?country .
  FILTER(?country != wd:Q17)
  FILTER NOT EXISTS { ?dev wdt:P17 wd:Q17 }
  ?dev rdfs:label ?devLabelEn .
  FILTER(LANG(?devLabelEn) = "en")
}`
	if rowsForeign, err := runSPARQL(ctxForeign, client, qForeign); err == nil {
		for _, r := range rowsForeign {
			if en := NormalizeName(r["devLabelEn"]); en != "" && !cache.JPDevNames[en] {
				cache.ForeignDevNames[en] = true
			}
		}
	}

	// Query 3: Individual (human) non-Japanese developers of Steam games via P27 (country of citizenship),
	// e.g., Toby Fox (US), ConcernedApe (US), LocalThunk (Canada), etc.
	ctxIndie, cancelIndie := context.WithTimeout(ctx, 18*time.Second)
	defer cancelIndie()
	qForeignHumans := `SELECT DISTINCT ?steamId ?devLabelEn WHERE {
  ?game wdt:P1733 ?steamId .
  ?game wdt:P178 ?dev .
  ?dev wdt:P27 ?country .
  FILTER(?country != wd:Q17)
  FILTER NOT EXISTS { ?dev wdt:P27 wd:Q17 }
  FILTER NOT EXISTS { ?game wdt:P495 wd:Q17 }
  ?dev rdfs:label ?devLabelEn .
  FILTER(LANG(?devLabelEn) = "en")
}`
	if rowsHumans, err := runSPARQL(ctxIndie, client, qForeignHumans); err == nil {
		for _, r := range rowsHumans {
			raw := strings.TrimSpace(r["devLabelEn"])
			if en := NormalizeName(raw); en != "" && !cache.JPDevNames[en] {
				cache.ForeignDevNames[en] = true
			}
			if idStr := r["steamId"]; idStr != "" {
				if id, err := strconv.Atoi(idStr); err == nil && id > 0 && !cache.JPAppIDs[id] {
					cache.ForeignAppIDs[id] = true
					if raw != "" && cache.ForeignAppDevs[id] == "" {
						cache.ForeignAppDevs[id] = raw
					}
				}
			}
		}
	}

	return cache, nil
}

func runSPARQL(ctx context.Context, client *http.Client, query string) ([]map[string]string, error) {
	u := wikidataSPARQLEndpoint + "?format=json&query=" + url.QueryEscape(query)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/sparql-results+json")
	req.Header.Set("User-Agent", "SteamSaleChecker/0.1 (Go desktop prototype)")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Results struct {
			Bindings []map[string]struct {
				Value string `json:"value"`
			} `json:"bindings"`
		} `json:"results"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}

	out := make([]map[string]string, 0, len(parsed.Results.Bindings))
	for _, b := range parsed.Results.Bindings {
		row := make(map[string]string, len(b))
		for k, v := range b {
			row[k] = v.Value
		}
		out = append(out, row)
	}
	return out, nil
}
