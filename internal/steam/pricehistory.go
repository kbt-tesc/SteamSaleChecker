package steam

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	augmentedSteamPricesEndpoint = "https://api.augmentedsteam.com/prices/v2"
	steamShopID                  = 61
)

// HistoricalLowStatus indicates how a game's current Steam sale price compares to its historical low.
type HistoricalLowStatus int

const (
	LowStatusNone      HistoricalLowStatus = iota
	LowStatusMatch                         // Current price equals recorded Steam JPY historical low
	LowStatusNewRecord                     // Current price beats recorded Steam JPY historical low
)

// PriceHistory holds Steam JPY historical lowest price & max discount data (via IsThereAnyDeal / AugmentedSteam).
type PriceHistory struct {
	AppID             int
	HasData           bool
	LowestPriceYen    int64
	LowestRegularYen  int64
	LowestDiscountPct int
	Currency          string
	RecordedAt        time.Time
	HistoryURL        string
}

// CompareCurrent compares the current Steam sale price (in Steam cents; JPY = yen * 100) against the historical low.
func (p *PriceHistory) CompareCurrent(finalPriceCents int64, discountPct int) HistoricalLowStatus {
	if p == nil || !p.HasData || p.Currency != "JPY" || p.LowestPriceYen <= 0 {
		return LowStatusNone
	}
	if finalPriceCents <= 0 || discountPct <= 0 {
		return LowStatusNone
	}
	curYen := finalPriceCents / 100
	if curYen < p.LowestPriceYen {
		return LowStatusNewRecord
	}
	if curYen == p.LowestPriceYen {
		return LowStatusMatch
	}
	return LowStatusNone
}

// FormattedLowestPrice returns the formatted JPY lowest price string (e.g. "¥1,980").
func (p *PriceHistory) FormattedLowestPrice() string {
	if p == nil || !p.HasData {
		return ""
	}
	if p.Currency == "JPY" {
		return "¥" + formatPriceInt64(p.LowestPriceYen)
	}
	return fmt.Sprintf("%s %d", p.Currency, p.LowestPriceYen)
}

// RecordedDateLabel returns YYYY-MM-DD in local time, or empty string if unknown.
func (p *PriceHistory) RecordedDateLabel() string {
	if p == nil || p.RecordedAt.IsZero() {
		return ""
	}
	return p.RecordedAt.Local().Format("2006-01-02")
}

const maxCachedPriceHistory = 1500

// priceHistoryCache is embedded on Client to avoid redundant lookups.
type priceHistoryCache struct {
	mu    sync.RWMutex
	items map[int]*PriceHistory
	order []int
}

func (p *priceHistoryCache) putLocked(appID int, h *PriceHistory) {
	if p.items == nil {
		p.items = make(map[int]*PriceHistory)
	}
	if _, exists := p.items[appID]; !exists {
		p.order = append(p.order, appID)
		for len(p.order) > maxCachedPriceHistory {
			evict := p.order[0]
			p.order = p.order[1:]
			delete(p.items, evict)
		}
		if cap(p.order) > maxCachedPriceHistory*2 {
			trimmed := make([]int, len(p.order))
			copy(trimmed, p.order)
			p.order = trimmed
		}
	}
	p.items[appID] = h
}

// CachedPriceHistory returns a cached PriceHistory entry if already fetched.
func (c *Client) CachedPriceHistory(appID int) (*PriceHistory, bool) {
	c.priceCache.mu.RLock()
	defer c.priceCache.mu.RUnlock()
	if c.priceCache.items == nil {
		return nil, false
	}
	h, ok := c.priceCache.items[appID]
	return h, ok
}

// SetCachedPriceHistory stores a PriceHistory entry in the client's in-memory cache.
func (c *Client) SetCachedPriceHistory(appID int, h *PriceHistory) {
	c.priceCache.mu.Lock()
	defer c.priceCache.mu.Unlock()
	c.priceCache.putLocked(appID, h)
}

// FetchPriceHistory batch-fetches Steam JPY historical lowest prices and max discounts
// for the specified AppIDs via AugmentedSteam / IsThereAnyDeal (no API key required).
func (c *Client) FetchPriceHistory(ctx context.Context, appIDs []int) (map[int]*PriceHistory, error) {
	result := make(map[int]*PriceHistory, len(appIDs))
	missing := make([]int, 0, len(appIDs))
	seen := make(map[int]bool, len(appIDs))

	c.priceCache.mu.RLock()
	for _, id := range appIDs {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		if c.priceCache.items != nil {
			if cached, ok := c.priceCache.items[id]; ok {
				result[id] = cached
				continue
			}
		}
		missing = append(missing, id)
	}
	c.priceCache.mu.RUnlock()

	if len(missing) == 0 {
		return result, nil
	}

	const batchSize = 50
	var firstErr error
	for start := 0; start < len(missing); start += batchSize {
		end := start + batchSize
		if end > len(missing) {
			end = len(missing)
		}
		chunk := missing[start:end]
		fetched, err := c.fetchPriceHistoryBatch(ctx, chunk)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}

		c.priceCache.mu.Lock()
		for _, id := range chunk {
			h, ok := fetched[id]
			if !ok {
				h = &PriceHistory{AppID: id, HasData: false}
			}
			c.priceCache.putLocked(id, h)
			result[id] = h
		}
		c.priceCache.mu.Unlock()
	}

	return result, firstErr
}

func (c *Client) fetchPriceHistoryBatch(ctx context.Context, appIDs []int) (map[int]*PriceHistory, error) {
	reqBody := map[string]any{
		"country": "JP",
		"apps":    appIDs,
		"shops":   []int{steamShopID},
	}
	rawReq, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, augmentedSteamPricesEndpoint, bytes.NewReader(rawReq))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SteamSaleChecker/0.2")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return nil, fmt.Errorf("price history API returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	return parseAugmentedSteamPrices(rawResp)
}

type augmentedPricesResponse struct {
	Prices map[string]augmentedPriceEntry `json:"prices"`
}

type augmentedPriceEntry struct {
	Lowest *struct {
		Shop struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"shop"`
		Price struct {
			Amount    float64 `json:"amount"`
			AmountInt int64   `json:"amountInt"`
			Currency  string  `json:"currency"`
		} `json:"price"`
		Regular struct {
			Amount    float64 `json:"amount"`
			AmountInt int64   `json:"amountInt"`
			Currency  string  `json:"currency"`
		} `json:"regular"`
		Cut       int    `json:"cut"`
		Timestamp string `json:"timestamp"`
	} `json:"lowest"`
	URLs struct {
		Info    string `json:"info"`
		History string `json:"history"`
	} `json:"urls"`
}

func parseAugmentedSteamPrices(raw []byte) (map[int]*PriceHistory, error) {
	var parsed augmentedPricesResponse
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("decode price history: %w", err)
	}

	out := make(map[int]*PriceHistory, len(parsed.Prices))
	for key, entry := range parsed.Prices {
		if !strings.HasPrefix(key, "app/") {
			continue
		}
		appID, err := strconv.Atoi(strings.TrimPrefix(key, "app/"))
		if err != nil || appID <= 0 {
			continue
		}
		h := &PriceHistory{
			AppID:      appID,
			HistoryURL: entry.URLs.History,
		}
		if entry.Lowest != nil && entry.Lowest.Price.Currency != "" {
			h.HasData = true
			h.Currency = entry.Lowest.Price.Currency
			h.LowestDiscountPct = entry.Lowest.Cut
			if entry.Lowest.Price.Amount > 0 {
				h.LowestPriceYen = int64(math.Round(entry.Lowest.Price.Amount))
			} else {
				h.LowestPriceYen = entry.Lowest.Price.AmountInt
			}
			if entry.Lowest.Regular.Amount > 0 {
				h.LowestRegularYen = int64(math.Round(entry.Lowest.Regular.Amount))
			} else {
				h.LowestRegularYen = entry.Lowest.Regular.AmountInt
			}
			if entry.Lowest.Timestamp != "" {
				if ts, err := time.Parse(time.RFC3339, entry.Lowest.Timestamp); err == nil {
					h.RecordedAt = ts
				}
			}
		}
		out[appID] = h
	}
	return out, nil
}

func formatPriceInt64(n int64) string {
	s := strconv.FormatInt(n, 10)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	rem := len(s) % 3
	if rem > 0 {
		b.WriteString(s[:rem])
	}
	for i := rem; i < len(s); i += 3 {
		if b.Len() > 0 {
			b.WriteByte(',')
		}
		b.WriteString(s[i : i+3])
	}
	return b.String()
}
