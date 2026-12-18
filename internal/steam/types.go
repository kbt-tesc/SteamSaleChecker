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
)

// Steam EContentDescriptorID values used for mature / NSFW content filtering.
const (
	ContentDescriptorSomeNudity       = 1 // Some Nudity or Sexual Content
	ContentDescriptorFrequentViolence = 2 // Frequent Violence or Gore
	ContentDescriptorAdultOnlySexual  = 3 // Adult Only Sexual Content
	ContentDescriptorFrequentNudity   = 4 // Frequent Nudity or Sexual Content
	ContentDescriptorAnyMature        = 5 // General Mature Content
)

// NSFW-related Steam user tag IDs.
const (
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

// QueryOptions configures a discounted games query against Steam.
type QueryOptions struct {
	Start              int
	Count              int
	Sort               int              // 1=Alphabetical, 10=Relevance/Popular, 11=TopSellers, 20=NewAndTrending
	MinDiscountPercent int              // >= 1 for discounted games only
	TagIDs             []int            // Must match all specified tags
	Controller         ControllerFilter // Optional server-side controller support criteria
	VR                 VRFilter         // Optional server-side VR support criteria
	SearchTerm         string           // Optional server-side keyword search across all Steam specials
	Exclusion          ContentExclusion // Optional server-side / fetch-time NSFW exclusion rules
	APIKey             string           // Optional Steam Web API key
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
