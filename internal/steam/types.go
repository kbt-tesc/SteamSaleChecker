package steam

// Tag represents a Steam store tag with localized Japanese name.
type Tag struct {
	TagID int    `json:"tagid"`
	Name  string `json:"name"`
}

// ControllerFilter specifies server-side / client-side controller support search criteria.
type ControllerFilter string

const (
	ControllerFilterAll  ControllerFilter = ""
	ControllerFilterFull ControllerFilter = "full" // Steam category 28 (Full Controller Support)
	ControllerFilterAny  ControllerFilter = "any"  // Steam category 28 or 18 (Full or Partial)
)

// VRFilter specifies server-side / client-side VR support search criteria.
type VRFilter string

const (
	VRFilterAll       VRFilter = ""
	VRFilterSupported VRFilter = "supported" // Steam categories 31, 53, 54 (VR Supported or VR Only)
	VRFilterOnly      VRFilter = "only"      // Steam category 54 (VR Only)
)

// Steam store query sort values for IStoreQueryService/Query/v1.
const (
	SortAlphabetical   = 1  // Alphabetical order (A -> Z)
	SortRelevance      = 10 // Relevance / Popular
	SortTopSellers     = 11 // Top Sellers
	SortNewAndTrending = 20 // New and Trending
	SortReleaseDate    = 40 // Release Date (newest first)
)

// CatalogScope selects which slice of the Steam store catalog to query.
type CatalogScope string

const (
	CatalogScopeSales      CatalogScope = ""            // Discounted games only (default)
	CatalogScopeReleased   CatalogScope = "released"    // Released games (including regular price)
	CatalogScopeComingSoon CatalogScope = "coming_soon" // Unreleased / Coming Soon games only
	CatalogScopeAll        CatalogScope = "all"         // All games (released + coming soon)
)

// EarlyAccessFilter specifies server-side / client-side Early Access criteria.
type EarlyAccessFilter string

const (
	EarlyAccessFilterAll     EarlyAccessFilter = ""
	EarlyAccessFilterOnly    EarlyAccessFilter = "only"    // Early Access only (tag 493 / is_early_access)
	EarlyAccessFilterExclude EarlyAccessFilter = "exclude" // Exclude Early Access (full releases only)
)

// Steam EContentDescriptorID values used for mature / NSFW content filtering.
const (
	ContentDescriptorSomeNudity       = 1 // Some Nudity or Sexual Content
	ContentDescriptorFrequentViolence = 2 // Frequent Violence or Gore
	ContentDescriptorAdultOnlySexual  = 3 // Adult Only Sexual Content
	ContentDescriptorFrequentNudity   = 4 // Frequent Nudity or Sexual Content
	ContentDescriptorAnyMature        = 5 // General Mature Content
)

// Notable Steam user/system tag IDs.
const (
	TagIDEarlyAccess   = 493
	TagIDHentai        = 9130
	TagIDNSFW          = 24904
	TagIDSexualContent = 12095
	TagIDNudity        = 6650
)

// ContentExclusion specifies NSFW / mature content exclusion rules applied during Steam queries.
type ContentExclusion struct {
	Enabled                bool
	ExcludeAdultOnly       bool // ContentDescriptorAdultOnlySexual (3)
	ExcludeFrequentNudity  bool // ContentDescriptorFrequentNudity (4)
	ExcludeSomeNudity      bool // ContentDescriptorSomeNudity (1)
	ExcludeViolenceGore    bool // ContentDescriptorFrequentViolence (2)
	ExcludeGeneralMature   bool // ContentDescriptorAnyMature (5)
	ExcludeHentaiNSFWTag   bool // TagIDHentai (9130), TagIDNSFW (24904)
	ExcludeSexualNudityTag bool // TagIDSexualContent (12095), TagIDNudity (6650)
}

// ExcludedDescriptorIDs returns the Steam content descriptor IDs to exclude.
func (e ContentExclusion) ExcludedDescriptorIDs() []int {
	if !e.Enabled {
		return nil
	}
	var out []int
	if e.ExcludeAdultOnly {
		out = append(out, ContentDescriptorAdultOnlySexual)
	}
	if e.ExcludeFrequentNudity {
		out = append(out, ContentDescriptorFrequentNudity)
	}
	if e.ExcludeSomeNudity {
		out = append(out, ContentDescriptorSomeNudity)
	}
	if e.ExcludeViolenceGore {
		out = append(out, ContentDescriptorFrequentViolence)
	}
	if e.ExcludeGeneralMature {
		out = append(out, ContentDescriptorAnyMature)
	}
	return out
}

// ExcludedTagIDs returns the Steam tag IDs to exclude.
func (e ContentExclusion) ExcludedTagIDs() []int {
	if !e.Enabled {
		return nil
	}
	var out []int
	if e.ExcludeHentaiNSFWTag {
		out = append(out, TagIDHentai, TagIDNSFW)
	}
	if e.ExcludeSexualNudityTag {
		out = append(out, TagIDSexualContent, TagIDNudity)
	}
	return out
}

// ActiveRuleCount returns how many individual exclusion checkboxes are active.
func (e ContentExclusion) ActiveRuleCount() int {
	if !e.Enabled {
		return 0
	}
	n := 0
	if e.ExcludeAdultOnly {
		n++
	}
	if e.ExcludeFrequentNudity {
		n++
	}
	if e.ExcludeSomeNudity {
		n++
	}
	if e.ExcludeViolenceGore {
		n++
	}
	if e.ExcludeGeneralMature {
		n++
	}
	if e.ExcludeHentaiNSFWTag {
		n++
	}
	if e.ExcludeSexualNudityTag {
		n++
	}
	return n
}

// IsActive returns true if exclusion is enabled and at least one rule is checked.
func (e ContentExclusion) IsActive() bool {
	return e.ActiveRuleCount() > 0
}

// MatchesExcluded returns true if an item with the given descriptors/tags should be excluded.
func (e ContentExclusion) MatchesExcluded(descriptorIDs, tagIDs []int) bool {
	if !e.Enabled {
		return false
	}
	for _, id := range e.ExcludedDescriptorIDs() {
		if containsInt(descriptorIDs, id) {
			return true
		}
	}
	for _, tid := range e.ExcludedTagIDs() {
		if containsInt(tagIDs, tid) {
			return true
		}
	}
	return false
}

// QueryOptions configures a catalog query against Steam.
type QueryOptions struct {
	Start              int
	Count              int
	Sort               int               // 1=Alphabetical, 10=Relevance/Popular, 11=TopSellers, 20=NewAndTrending, 40=ReleaseDate
	Scope              CatalogScope      // ""=Sales, "released", "coming_soon", "all"
	MinDiscountPercent int               // >= 1 for discounted games only (used when Scope == CatalogScopeSales)
	TagIDs             []int             // Must match all specified tags
	EarlyAccess        EarlyAccessFilter // Optional Early Access inclusion/exclusion criteria
	Controller         ControllerFilter  // Optional server-side controller support criteria
	VR                 VRFilter          // Optional server-side VR support criteria
	SearchTerm         string            // Optional server-side keyword search
	Exclusion          ContentExclusion  // Optional server-side / fetch-time NSFW exclusion rules
	APIKey             string            // Optional Steam Web API key
}

// GameItem represents a normalized Steam game in Japan (JPY, Japanese title when available).
type GameItem struct {
	AppID                int
	Name                 string
	ShortDescription     string
	Developers           []string
	Publishers           []string
	TagIDs               []int
	ContentDescriptorIDs []int
	OriginalPriceCents   int64
	FinalPriceCents      int64
	FormattedOriginal    string
	FormattedFinal       string
	DiscountPercent      int
	DiscountEndUnix      int64
	IsFree               bool
	IsEarlyAccess        bool
	IsComingSoon         bool
	ReleaseDateText      string
	ThumbnailURL         string
	HeaderURL            string
	Screenshots          []string
	StoreURL             string
	WinSupport           bool
	MacSupport           bool
	LinuxSupport         bool
	SteamDeckCompat      int // 3=Verified, 2=Playable, 1=Unsupported, 0=Unknown
	ControllerFull       bool
	ControllerSupported  bool
	VRSupported          bool
	VROnly               bool
	ReviewCount          int
	ReviewPercent        int
	ReviewScoreLabel     string
	ReleaseDateUnix      int64
}

// IsEarlyAccessGame returns true if Steam flags the game as Early Access or tags it with Early Access (493).
func (g GameItem) IsEarlyAccessGame() bool {
	return g.IsEarlyAccess || containsInt(g.TagIDs, TagIDEarlyAccess)
}

// MatchesEarlyAccess returns true if the game satisfies the requested Early Access criteria.
func (g GameItem) MatchesEarlyAccess(ea EarlyAccessFilter) bool {
	switch ea {
	case EarlyAccessFilterOnly:
		return g.IsEarlyAccessGame()
	case EarlyAccessFilterExclude:
		return !g.IsEarlyAccessGame()
	default:
		return true
	}
}

// MatchesHardware returns true if the game satisfies the requested controller & VR criteria.
func (g GameItem) MatchesHardware(ctrl ControllerFilter, vr VRFilter) bool {
	switch ctrl {
	case ControllerFilterFull:
		if !g.ControllerFull {
			return false
		}
	case ControllerFilterAny:
		if !g.ControllerSupported {
			return false
		}
	}
	switch vr {
	case VRFilterSupported:
		if !g.VRSupported {
			return false
		}
	case VRFilterOnly:
		if !g.VROnly {
			return false
		}
	}
	return true
}

// QueryResult holds a page of Steam sale items plus total matching count.
type QueryResult struct {
	TotalMatching int
	Items         []GameItem
}

// PlayerProfile holds verified Steam profile metadata.
type PlayerProfile struct {
	SteamID                  string
	PersonaName              string
	CommunityVisibilityState int // 3 = Public
}

// WishlistEntry represents one item returned by IWishlistService/GetWishlist/v1.
type WishlistEntry struct {
	AppID     int   `json:"appid"`
	Priority  int   `json:"priority"`
	DateAdded int64 `json:"date_added"`
}

// OwnedGameEntry represents one owned game returned by IPlayerService/GetOwnedGames/v1.
type OwnedGameEntry struct {
	AppID           int    `json:"appid"`
	Name            string `json:"name"`
	PlaytimeForever int    `json:"playtime_forever"`
}
