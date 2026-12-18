package steam

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	resolveVanityEndpoint   = "https://api.steampowered.com/ISteamUser/ResolveVanityURL/v1/"
	playerSummariesEndpoint = "https://api.steampowered.com/ISteamUser/GetPlayerSummaries/v2/"
	ownedGamesEndpoint      = "https://api.steampowered.com/IPlayerService/GetOwnedGames/v1/"
	wishlistEndpoint        = "https://api.steampowered.com/IWishlistService/GetWishlist/v1/"
)

var (
	reSteamID64  = regexp.MustCompile(`^\d{17}$`)
	reProfileURL = regexp.MustCompile(`(?i)steamcommunity\.com/profiles/(\d{17})`)
	reVanityURL  = regexp.MustCompile(`(?i)steamcommunity\.com/id/([^/?#]+)`)
)

// ResolveSteamID accepts a 17-digit SteamID64, a steamcommunity.com profile/vanity URL,
// or a bare custom vanity name, and resolves it to a 17-digit SteamID64.
func (c *Client) ResolveSteamID(ctx context.Context, apiKey, rawInput string) (string, error) {
	s := strings.TrimSpace(rawInput)
	if s == "" {
		return "", fmt.Errorf("SteamID またはプロフィールURLを入力してください")
	}

	// Direct 17-digit SteamID64
	if reSteamID64.MatchString(s) {
		return s, nil
	}
	// https://steamcommunity.com/profiles/76561198...
	if m := reProfileURL.FindStringSubmatch(s); len(m) == 2 {
		return m[1], nil
	}

	// Vanity URL or bare custom ID -> needs API key
	vanity := s
	if m := reVanityURL.FindStringSubmatch(s); len(m) == 2 {
		vanity = m[1]
	}
	vanity = strings.Trim(vanity, "/")

	if strings.TrimSpace(apiKey) == "" {
		return "", fmt.Errorf("カスタムID (%s) の解決には Steam Web API キーが必要です（17桁の SteamID64 ならキーなしでも指定可能）", vanity)
	}

	params := url.Values{}
	params.Set("key", strings.TrimSpace(apiKey))
	params.Set("vanityurl", vanity)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resolveVanityEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "SteamSaleChecker/0.1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		return "", fmt.Errorf("Steam Web API キーが無効です (HTTP 403)")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ResolveVanityURL returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Response struct {
			Success int    `json:"success"`
			SteamID string `json:"steamid"`
			Message string `json:"message"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return "", err
	}
	if parsed.Response.Success != 1 || parsed.Response.SteamID == "" {
		return "", fmt.Errorf("カスタムID「%s」が見つかりませんでした (%s)", vanity, parsed.Response.Message)
	}
	return parsed.Response.SteamID, nil
}

// VerifyUser validates the API key and fetches the user's Steam profile summary.
func (c *Client) VerifyUser(ctx context.Context, apiKey, steamID64 string) (*PlayerProfile, error) {
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("Steam Web API キーが未設定です")
	}
	params := url.Values{}
	params.Set("key", strings.TrimSpace(apiKey))
	params.Set("steamids", strings.TrimSpace(steamID64))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, playerSummariesEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SteamSaleChecker/0.1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("Steam Web API キーが無効です (HTTP 403)")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GetPlayerSummaries returned HTTP %d", resp.StatusCode)
	}

	var parsed struct {
		Response struct {
			Players []struct {
				SteamID                  string `json:"steamid"`
				PersonaName              string `json:"personaname"`
				CommunityVisibilityState int    `json:"communityvisibilitystate"`
			} `json:"players"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Response.Players) == 0 {
		return nil, fmt.Errorf("SteamID %s のプロフィールが見つかりませんでした", steamID64)
	}
	p := parsed.Response.Players[0]
	return &PlayerProfile{
		SteamID:                  p.SteamID,
		PersonaName:              p.PersonaName,
		CommunityVisibilityState: p.CommunityVisibilityState,
	}, nil
}

// FetchOwnedGames retrieves the set of Steam AppIDs owned by the user.
// Requires a valid Steam Web API key and public game details on the Steam profile.
func (c *Client) FetchOwnedGames(ctx context.Context, apiKey, steamID64 string) (map[int]bool, error) {
	entries, err := c.FetchOwnedGamesDetailed(ctx, apiKey, steamID64)
	if err != nil {
		return nil, err
	}
	owned := make(map[int]bool, len(entries))
	for _, g := range entries {
		if g.AppID > 0 {
			owned[g.AppID] = true
		}
	}
	return owned, nil
}

// FetchOwnedGamesDetailed retrieves all games owned by the user including AppID, Name, and Playtime.
// Requires a valid Steam Web API key and public game details on the Steam profile.
func (c *Client) FetchOwnedGamesDetailed(ctx context.Context, apiKey, steamID64 string) ([]OwnedGameEntry, error) {
	if strings.TrimSpace(apiKey) == "" || strings.TrimSpace(steamID64) == "" {
		return nil, nil
	}
	params := url.Values{}
	params.Set("key", strings.TrimSpace(apiKey))
	params.Set("steamid", strings.TrimSpace(steamID64))
	params.Set("include_appinfo", "true")
	params.Set("include_played_free_games", "true")
	params.Set("format", "json")

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ownedGamesEndpoint+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SteamSaleChecker/0.1")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusForbidden {
		return nil, fmt.Errorf("APIキーが無効です (HTTP 403)")
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return nil, fmt.Errorf("GetOwnedGames returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Response struct {
			GameCount int              `json:"game_count"`
			Games     []OwnedGameEntry `json:"games"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode owned games: %w", err)
	}

	out := make([]OwnedGameEntry, 0, len(parsed.Response.Games))
	for _, g := range parsed.Response.Games {
		if g.AppID > 0 {
			g.Name = unescapeSteamText(g.Name)
			out = append(out, g)
		}
	}
	return out, nil
}

// FetchWishlist retrieves all wishlist entries for the user via IWishlistService/GetWishlist/v1.
func (c *Client) FetchWishlist(ctx context.Context, apiKey, steamID64 string) ([]WishlistEntry, error) {
	if strings.TrimSpace(steamID64) == "" {
		return nil, nil
	}
	params := url.Values{}
	params.Set("steamid", strings.TrimSpace(steamID64))
	if strings.TrimSpace(apiKey) != "" {
		params.Set("key", strings.TrimSpace(apiKey))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, wishlistEndpoint+"?"+params.Encode(), nil)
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
		return nil, fmt.Errorf("GetWishlist returned HTTP %d: %s", resp.StatusCode, string(body))
	}

	var parsed struct {
		Response struct {
			Items []WishlistEntry `json:"items"`
		} `json:"response"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode wishlist: %w", err)
	}
	return parsed.Response.Items, nil
}

// FetchStoreItems batch-fetches detailed JP store metadata for arbitrary AppIDs (e.g., an entire wishlist)
// using IStoreBrowseService/GetItems/v1 in chunks of 50 AppIDs per request.
func (c *Client) FetchStoreItems(ctx context.Context, appIDs []int, apiKey string, includeNonDiscounted bool) ([]GameItem, error) {
	return c.FetchStoreItemsWithExclusion(ctx, appIDs, apiKey, includeNonDiscounted, ContentExclusion{})
}

// FetchStoreItemsWithExclusion batch-fetches store metadata and omits items matching exclusion rules.
func (c *Client) FetchStoreItemsWithExclusion(ctx context.Context, appIDs []int, apiKey string, includeNonDiscounted bool, exclusion ContentExclusion) ([]GameItem, error) {
	if len(appIDs) == 0 {
		return nil, nil
	}

	const batchSize = 50
	out := make([]GameItem, 0, len(appIDs))
	seen := make(map[int]bool, len(appIDs))
	skipMatureShots := exclusion.IsActive()

	for start := 0; start < len(appIDs); start += batchSize {
		end := start + batchSize
		if end > len(appIDs) {
			end = len(appIDs)
		}

		ids := make([]map[string]int, 0, end-start)
		for _, id := range appIDs[start:end] {
			if id > 0 && !seen[id] {
				seen[id] = true
				ids = append(ids, map[string]int{"appid": id})
			}
		}
		if len(ids) == 0 {
			continue
		}

		payload := map[string]any{
			"ids": ids,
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
		if strings.TrimSpace(apiKey) != "" {
			params.Set("key", strings.TrimSpace(apiKey))
		}

		reqURL := storeBrowseEndpoint + "?" + params.Encode()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "SteamSaleChecker/0.1")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
			resp.Body.Close()
			return nil, fmt.Errorf("IStoreBrowseService returned HTTP %d: %s", resp.StatusCode, string(body))
		}

		var apiResp storeBrowseResponse
		decodeErr := json.NewDecoder(resp.Body).Decode(&apiResp)
		resp.Body.Close()
		if decodeErr != nil {
			return nil, fmt.Errorf("decode browse response: %w", decodeErr)
		}

		for _, si := range apiResp.Response.StoreItems {
			if exclusion.MatchesExcluded(si.ContentDescriptorIDs, si.TagIDs) {
				continue
			}
			item, ok := convertStoreItem(si, includeNonDiscounted, skipMatureShots)
			if ok {
				out = append(out, item)
			}
		}
	}

	return out, nil
}

func convertStoreItem(si storeItemDTO, includeNonDiscounted bool, skipMatureScreenshots bool) (GameItem, bool) {
	if si.AppID == 0 || !si.Visible {
		return GameItem{}, false
	}
	if !includeNonDiscounted && si.BestPurchaseOption.DiscountPct <= 0 {
		return GameItem{}, false
	}

	devs := make([]string, 0, len(si.BasicInfo.Developers))
	for _, d := range si.BasicInfo.Developers {
		if name := unescapeSteamText(d.Name); name != "" {
			devs = append(devs, name)
		}
	}
	pubs := make([]string, 0, len(si.BasicInfo.Publishers))
	for _, p := range si.BasicInfo.Publishers {
		if name := unescapeSteamText(p.Name); name != "" {
			pubs = append(pubs, name)
		}
	}

	thumbURL := buildAssetURL(si.Assets.AssetURLFormat, si.Assets.SmallCapsule, si.AppID, "capsule_231x87.jpg")
	headerURL := buildAssetURL(si.Assets.AssetURLFormat, si.Assets.Header, si.AppID, "header.jpg")

	origCents, _ := strconv.ParseInt(si.BestPurchaseOption.OriginalPriceInCents, 10, 64)
	finalCents, _ := strconv.ParseInt(si.BestPurchaseOption.FinalPriceInCents, 10, 64)

	var endUnix int64
	if len(si.BestPurchaseOption.ActiveDiscounts) > 0 {
		endUnix = si.BestPurchaseOption.ActiveDiscounts[0].DiscountEndDate
	}

	type shotEntry struct {
		filename string
		ordinal  int
	}
	shotsRaw := make([]shotEntry, 0, len(si.Screenshots.AllAges)+len(si.Screenshots.Mature))
	for _, s := range si.Screenshots.AllAges {
		if s.Filename != "" {
			shotsRaw = append(shotsRaw, shotEntry{filename: s.Filename, ordinal: s.Ordinal})
		}
	}
	if !skipMatureScreenshots && len(shotsRaw) < 4 {
		for _, s := range si.Screenshots.Mature {
			if s.Filename != "" {
				shotsRaw = append(shotsRaw, shotEntry{filename: s.Filename, ordinal: s.Ordinal})
			}
		}
	}
	sort.Slice(shotsRaw, func(i, j int) bool { return shotsRaw[i].ordinal < shotsRaw[j].ordinal })
	screenshots := make([]string, 0, 4)
	for _, s := range shotsRaw {
		if len(screenshots) >= 4 {
			break
		}
		screenshots = append(screenshots, buildScreenshotURL(s.filename))
	}

	ctrlFull := containsInt(si.Categories.ControllerCategoryIDs, 28)
	ctrlSupported := ctrlFull || len(si.Categories.ControllerCategoryIDs) > 0
	vrOnly := si.Platforms.VRSupport.VRHMDOnly || containsInt(si.Categories.FeatureCategoryIDs, 54)
	vrSupported := vrOnly || si.Platforms.VRSupport.VRHMD ||
		containsInt(si.Categories.FeatureCategoryIDs, 31) ||
		containsInt(si.Categories.FeatureCategoryIDs, 53)

	return GameItem{
		AppID:                si.AppID,
		Name:                 unescapeSteamText(si.Name),
		ShortDescription:     unescapeSteamText(si.BasicInfo.ShortDescription),
		Developers:           devs,
		Publishers:           pubs,
		TagIDs:               si.TagIDs,
		ContentDescriptorIDs: si.ContentDescriptorIDs,
		OriginalPriceCents:  origCents,
		FinalPriceCents:     finalCents,
		FormattedOriginal:   si.BestPurchaseOption.FormattedOriginalPrice,
		FormattedFinal:      si.BestPurchaseOption.FormattedFinalPrice,
		DiscountPercent:     si.BestPurchaseOption.DiscountPct,
		DiscountEndUnix:     endUnix,
		IsFree:              si.IsFree,
		IsEarlyAccess:       si.IsEarlyAccess || si.Release.IsEarlyAccess || containsInt(si.TagIDs, TagIDEarlyAccess),
		IsComingSoon:        si.Release.IsComingSoon,
		ReleaseDateText:     unescapeSteamText(si.Release.CustomReleaseDateMessage),
		ThumbnailURL:        thumbURL,
		HeaderURL:           headerURL,
		Screenshots:         screenshots,
		StoreURL:            fmt.Sprintf("https://store.steampowered.com/app/%d/?l=japanese&cc=jp", si.AppID),
		WinSupport:          si.Platforms.Windows,
		MacSupport:          si.Platforms.Mac,
		LinuxSupport:        si.Platforms.SteamOSLinux,
		SteamDeckCompat:     si.Platforms.SteamDeckCompat,
		ControllerFull:      ctrlFull,
		ControllerSupported: ctrlSupported,
		VRSupported:         vrSupported,
		VROnly:              vrOnly,
		ReviewCount:         si.Reviews.SummaryFiltered.ReviewCount,
		ReviewPercent:       si.Reviews.SummaryFiltered.PercentPositive,
		ReviewScoreLabel:    unescapeSteamText(si.Reviews.SummaryFiltered.ReviewScoreLabel),
		ReleaseDateUnix:     si.Release.SteamReleaseDate,
	}, true
}

func containsInt(list []int, target int) bool {
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func buildScreenshotURL(filename string) string {
	if strings.HasPrefix(filename, "http://") || strings.HasPrefix(filename, "https://") {
		return filename
	}
	// Request Steam's crisp 600x338 preview variant to keep screenshot downloads fast & lightweight.
	if idx := strings.Index(filename, ".jpg"); idx > 0 {
		filename = filename[:idx] + ".600x338.jpg" + filename[idx+4:]
	}
	return steamCDNBase + strings.TrimPrefix(filename, "/")
}
