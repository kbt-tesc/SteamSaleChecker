package steam

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// unescapeSteamText decodes HTML entities (including Steam's occasional double-encoded entities
// like &amp;amp; or &#39;) and normalizes non-breaking spaces.
func unescapeSteamText(s string) string {
	if s == "" {
		return ""
	}
	for i := 0; i < 2; i++ {
		next := html.UnescapeString(s)
		if next == s {
			break
		}
		s = next
	}
	s = strings.ReplaceAll(s, "\u00a0", " ")
	return strings.TrimSpace(s)
}

const (
	storeQueryEndpoint  = "https://api.steampowered.com/IStoreQueryService/Query/v1/"
	storeBrowseEndpoint = "https://api.steampowered.com/IStoreBrowseService/GetItems/v1/"
	storeSearchEndpoint = "https://store.steampowered.com/search/results/"
	popularTagsURL      = "https://store.steampowered.com/tagdata/populartags/japanese"
	steamCDNBase        = "https://shared.fastly.steamstatic.com/store_item_assets/"
)

var reSearchAppID = regexp.MustCompile(`data-ds-appid="([0-9,]+)"`)

// Client talks to Steam Storefront / Web API endpoints.
type Client struct {
	httpClient *http.Client
	priceCache priceHistoryCache
}

// NewClient creates a Steam API client with sensible timeouts.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 25 * time.Second,
		},
	}
}

// FetchPopularTags retrieves Steam tags with Japanese names (no API key required).
func (c *Client) FetchPopularTags(ctx context.Context) ([]Tag, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, popularTagsURL, nil)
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
		return nil, fmt.Errorf("steam tags API returned HTTP %d", resp.StatusCode)
	}

	var tags []Tag
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return nil, fmt.Errorf("decode tags: %w", err)
	}
	for i := range tags {
		tags[i].Name = unescapeSteamText(tags[i].Name)
	}
	return tags, nil
}

// QueryDiscountedGames fetches games in Japan (JPY, Japanese titles when available) matching opts.Scope
// (discounted sales by default, or released / coming soon / all games).
// When SearchTerm is specified, it searches via the Store Search endpoint and enriches via IStoreBrowseService/GetItems/v1.
func (c *Client) QueryDiscountedGames(ctx context.Context, opts QueryOptions) (*QueryResult, error) {
	if opts.Count <= 0 {
		opts.Count = 50
	}
	isSalesScope := opts.Scope == CatalogScopeSales || opts.Scope == ""
	if isSalesScope && opts.MinDiscountPercent <= 0 {
		opts.MinDiscountPercent = 1
	}
	if strings.TrimSpace(opts.SearchTerm) != "" {
		return c.searchDiscountedGames(ctx, opts)
	}

	filters := map[string]any{
		"type_filters": map[string]any{
			"include_games": true,
		},
	}
	switch opts.Scope {
	case CatalogScopeReleased:
		filters["released_only"] = true
	case CatalogScopeComingSoon:
		filters["coming_soon_only"] = true
	case CatalogScopeAll:
		// No release-state or discount restriction
	default:
		filters["price_filters"] = map[string]any{
			"min_discount_percent": opts.MinDiscountPercent,
		}
	}

	mustTags := make([]int, 0, len(opts.TagIDs)+1)
	mustTags = append(mustTags, opts.TagIDs...)
	if opts.EarlyAccess == EarlyAccessFilterOnly && !containsInt(mustTags, TagIDEarlyAccess) {
		mustTags = append(mustTags, TagIDEarlyAccess)
	}
	if len(mustTags) > 0 {
		mustMatch := make([]map[string]any, 0, len(mustTags))
		for _, tid := range mustTags {
			mustMatch = append(mustMatch, map[string]any{
				"tagids": []int{tid},
			})
		}
		filters["tagids_must_match"] = mustMatch
	}
	if catFilters := buildCategoryFilters(opts); len(catFilters) > 0 {
		filters["categoryids_must_match"] = catFilters
	}
	if exCDs := opts.Exclusion.ExcludedDescriptorIDs(); len(exCDs) > 0 {
		filters["content_descriptors_excluded"] = exCDs
	}
	exTags := append([]int(nil), opts.Exclusion.ExcludedTagIDs()...)
	if opts.EarlyAccess == EarlyAccessFilterExclude && !containsInt(exTags, TagIDEarlyAccess) {
		exTags = append(exTags, TagIDEarlyAccess)
	}
	if len(exTags) > 0 {
		filters["tagids_exclude"] = exTags
	}

	payload := map[string]any{
		"query": map[string]any{
			"start":   opts.Start,
			"count":   opts.Count,
			"sort":    opts.Sort,
			"filters": filters,
		},
		"context": map[string]any{
			"language":     "japanese",
			"country_code": "JP",
			"steam_realm":  1,
		},
		"data_request": map[string]any{
			"include_assets":      true,
			"include_basic_info":  true,
			"include_tag_count":   15,
			"include_release":     true,
			"include_reviews":     true,
			"include_platforms":   true,
			"include_screenshots": true,
		},
	}

	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	params := url.Values{}
	params.Set("input_json", string(rawJSON))
	if strings.TrimSpace(opts.APIKey) != "" {
		params.Set("key", strings.TrimSpace(opts.APIKey))
	}

	reqURL := storeQueryEndpoint + "?" + params.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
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
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("steam query API returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var apiResp storeQueryResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode query response: %w", err)
	}

	items := make([]GameItem, 0, len(apiResp.Response.StoreItems))
	skipMatureShots := opts.Exclusion.IsActive()
	includeNonDiscounted := !isSalesScope
	for _, si := range apiResp.Response.StoreItems {
		if opts.Exclusion.MatchesExcluded(si.ContentDescriptorIDs, si.TagIDs) {
			continue
		}
		if item, ok := convertStoreItem(si, includeNonDiscounted, skipMatureShots); ok {
			if !item.MatchesEarlyAccess(opts.EarlyAccess) {
				continue
			}
			items = append(items, item)
		}
	}

	return &QueryResult{
		TotalMatching: apiResp.Response.Metadata.TotalMatchingRecords,
		Items:         items,
	}, nil
}

func buildCategoryFilters(opts QueryOptions) []map[string]any {
	var out []map[string]any
	switch opts.Controller {
	case ControllerFilterFull:
		out = append(out, map[string]any{"categoryids": []int{28}})
	case ControllerFilterAny:
		out = append(out, map[string]any{"categoryids": []int{28, 18}})
	}
	switch opts.VR {
	case VRFilterSupported:
		out = append(out, map[string]any{"categoryids": []int{31, 53, 54}})
	case VRFilterOnly:
		out = append(out, map[string]any{"categoryids": []int{54}})
	}
	return out
}

func (c *Client) searchDiscountedGames(ctx context.Context, opts QueryOptions) (*QueryResult, error) {
	isSalesScope := opts.Scope == CatalogScopeSales || opts.Scope == ""

	params := url.Values{}
	params.Set("term", strings.TrimSpace(opts.SearchTerm))
	params.Set("start", strconv.Itoa(opts.Start))
	params.Set("count", strconv.Itoa(opts.Count))
	if isSalesScope {
		params.Set("specials", "1")
	}
	params.Set("category1", "998") // Games only
	params.Set("cc", "jp")
	params.Set("l", "japanese")
	params.Set("infinite", "1")

	reqTags := make([]int, 0, len(opts.TagIDs)+1)
	reqTags = append(reqTags, opts.TagIDs...)
	if opts.EarlyAccess == EarlyAccessFilterOnly && !containsInt(reqTags, TagIDEarlyAccess) {
		reqTags = append(reqTags, TagIDEarlyAccess)
	}
	if len(reqTags) > 0 {
		tagStrs := make([]string, 0, len(reqTags))
		for _, tid := range reqTags {
			tagStrs = append(tagStrs, strconv.Itoa(tid))
		}
		params.Set("tags", strings.Join(tagStrs, ","))
	}
	if opts.Controller == ControllerFilterFull {
		params.Set("category2", "28")
	}
	switch opts.VR {
	case VRFilterOnly:
		params.Set("vrsupport", "401")
	case VRFilterSupported:
		params.Set("vrsupport", "402")
	}
	switch opts.Sort {
	case SortAlphabetical:
		params.Set("sort_by", "Name_ASC")
	case SortReleaseDate:
		params.Set("sort_by", "Released_DESC")
	}
	if exCDs := opts.Exclusion.ExcludedDescriptorIDs(); len(exCDs) > 0 {
		for _, cd := range exCDs {
			params.Add("excluded_content_descriptors[]", strconv.Itoa(cd))
		}
	}
	exTags := append([]int(nil), opts.Exclusion.ExcludedTagIDs()...)
	if opts.EarlyAccess == EarlyAccessFilterExclude && !containsInt(exTags, TagIDEarlyAccess) {
		exTags = append(exTags, TagIDEarlyAccess)
	}
	if len(exTags) > 0 {
		exTagStrs := make([]string, 0, len(exTags))
		for _, tid := range exTags {
			exTagStrs = append(exTagStrs, strconv.Itoa(tid))
		}
		params.Set("untags", strings.Join(exTagStrs, ","))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, storeSearchEndpoint+"?"+params.Encode(), nil)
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
		return nil, fmt.Errorf("steam search API returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var searchResp struct {
		Success     int    `json:"success"`
		TotalCount  int    `json:"total_count"`
		ResultsHTML string `json:"results_html"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, fmt.Errorf("decode search response: %w", err)
	}

	matches := reSearchAppID.FindAllStringSubmatch(searchResp.ResultsHTML, -1)
	appIDs := make([]int, 0, len(matches))
	seen := make(map[int]bool, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		// Skip multi-app bundles if comma-separated; otherwise parse single AppID.
		rawID := strings.Split(m[1], ",")[0]
		id, err := strconv.Atoi(rawID)
		if err == nil && id > 0 && !seen[id] {
			seen[id] = true
			appIDs = append(appIDs, id)
		}
	}

	if len(appIDs) == 0 {
		return &QueryResult{TotalMatching: searchResp.TotalCount, Items: nil}, nil
	}

	detailed, err := c.FetchStoreItemsWithExclusion(ctx, appIDs, opts.APIKey, !isSalesScope, opts.Exclusion)
	if err != nil {
		return nil, err
	}

	// Preserve Steam search result ordering and enforce Scope + MinDiscountPercent + EarlyAccess + hardware criteria.
	byID := make(map[int]GameItem, len(detailed))
	for _, it := range detailed {
		if isSalesScope && it.DiscountPercent < opts.MinDiscountPercent {
			continue
		}
		if opts.Scope == CatalogScopeReleased && it.IsComingSoon {
			continue
		}
		if opts.Scope == CatalogScopeComingSoon && !it.IsComingSoon {
			continue
		}
		if !it.MatchesEarlyAccess(opts.EarlyAccess) {
			continue
		}
		if it.MatchesHardware(opts.Controller, opts.VR) {
			byID[it.AppID] = it
		}
	}

	ordered := make([]GameItem, 0, len(byID))
	for _, id := range appIDs {
		if it, ok := byID[id]; ok {
			ordered = append(ordered, it)
		}
	}

	return &QueryResult{
		TotalMatching: searchResp.TotalCount,
		Items:         ordered,
	}, nil
}

// DownloadBytes fetches raw image bytes from a Steam CDN URL.
func (c *Client) DownloadBytes(ctx context.Context, rawURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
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
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
}

func buildAssetURL(format, filename string, appID int, fallbackName string) string {
	if filename == "" {
		filename = fallbackName
	}
	if strings.HasPrefix(filename, "http://") || strings.HasPrefix(filename, "https://") {
		return filename
	}
	if format != "" && strings.Contains(format, "${FILENAME}") {
		rel := strings.ReplaceAll(format, "${FILENAME}", filename)
		return steamCDNBase + strings.TrimPrefix(rel, "/")
	}
	return fmt.Sprintf("%ssteam/apps/%d/%s", steamCDNBase, appID, filename)
}

type storeItemDTO struct {
	AppID                int    `json:"appid"`
	Name                 string `json:"name"`
	Visible              bool   `json:"visible"`
	IsFree               bool   `json:"is_free"`
	IsEarlyAccess        bool   `json:"is_early_access"`
	TagIDs               []int  `json:"tagids"`
	ContentDescriptorIDs []int  `json:"content_descriptorids"`
	BasicInfo struct {
		ShortDescription string `json:"short_description"`
		Developers       []struct {
			Name string `json:"name"`
		} `json:"developers"`
		Publishers []struct {
			Name string `json:"name"`
		} `json:"publishers"`
	} `json:"basic_info"`
	Assets struct {
		AssetURLFormat string `json:"asset_url_format"`
		SmallCapsule   string `json:"small_capsule"`
		Header         string `json:"header"`
		MainCapsule    string `json:"main_capsule"`
	} `json:"assets"`
	Release struct {
		SteamReleaseDate         int64  `json:"steam_release_date"`
		IsComingSoon             bool   `json:"is_coming_soon"`
		IsEarlyAccess            bool   `json:"is_early_access"`
		CustomReleaseDateMessage string `json:"custom_release_date_message"`
	} `json:"release"`
	Platforms struct {
		Windows         bool `json:"windows"`
		Mac             bool `json:"mac"`
		SteamOSLinux    bool `json:"steamos_linux"`
		SteamDeckCompat int  `json:"steam_deck_compat_category"`
		VRSupport       struct {
			VRHMD     bool `json:"vrhmd"`
			VRHMDOnly bool `json:"vrhmd_only"`
		} `json:"vr_support"`
	} `json:"platforms"`
	Categories struct {
		ControllerCategoryIDs []int `json:"controller_categoryids"`
		FeatureCategoryIDs    []int `json:"feature_categoryids"`
	} `json:"categories"`
	Screenshots struct {
		AllAges []struct {
			Filename string `json:"filename"`
			Ordinal  int    `json:"ordinal"`
		} `json:"all_ages_screenshots"`
		Mature []struct {
			Filename string `json:"filename"`
			Ordinal  int    `json:"ordinal"`
		} `json:"mature_content_screenshots"`
	} `json:"screenshots"`
	Reviews struct {
		SummaryFiltered struct {
			ReviewCount      int    `json:"review_count"`
			PercentPositive  int    `json:"percent_positive"`
			ReviewScoreLabel string `json:"review_score_label"`
		} `json:"summary_filtered"`
	} `json:"reviews"`
	BestPurchaseOption struct {
		OriginalPriceInCents   string `json:"original_price_in_cents"`
		FinalPriceInCents      string `json:"final_price_in_cents"`
		FormattedOriginalPrice string `json:"formatted_original_price"`
		FormattedFinalPrice    string `json:"formatted_final_price"`
		DiscountPct            int    `json:"discount_pct"`
		ActiveDiscounts        []struct {
			DiscountEndDate int64 `json:"discount_end_date"`
		} `json:"active_discounts"`
	} `json:"best_purchase_option"`
}

type storeQueryResponse struct {
	Response struct {
		Metadata struct {
			TotalMatchingRecords int `json:"total_matching_records"`
			Start                int `json:"start"`
			Count                int `json:"count"`
		} `json:"metadata"`
		StoreItems []storeItemDTO `json:"store_items"`
	} `json:"response"`
}

type storeBrowseResponse struct {
	Response struct {
		StoreItems []storeItemDTO `json:"store_items"`
	} `json:"response"`
}
