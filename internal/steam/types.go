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

// QueryOptions configures a discounted games query against Steam.
type QueryOptions struct {
	Start              int
	Count              int
	Sort               int              // 10=Relevance/Popular, 11=TopSellers, 20=NewAndTrending, 30=ConcurrentUsers, 40=ReleaseDate
	MinDiscountPercent int              // >= 1 for discounted games only
	TagIDs             []int            // Must match all specified tags
	Controller         ControllerFilter // Optional server-side controller support criteria
	VR                 VRFilter         // Optional server-side VR support criteria
	SearchTerm         string           // Optional server-side keyword search across all Steam specials
	APIKey             string           // Optional Steam Web API key
}

// GameItem represents a normalized Steam game in Japan (JPY, Japanese title when available).
type GameItem struct {
	AppID               int
	Name                string
	ShortDescription    string
	Developers          []string
	Publishers          []string
	TagIDs              []int
	OriginalPriceCents  int64
	FinalPriceCents     int64
	FormattedOriginal   string
	FormattedFinal      string
	DiscountPercent     int
	DiscountEndUnix     int64
	ThumbnailURL        string
	HeaderURL           string
	Screenshots         []string
	StoreURL            string
	WinSupport          bool
	MacSupport          bool
	LinuxSupport        bool
	SteamDeckCompat     int // 3=Verified, 2=Playable, 1=Unsupported, 0=Unknown
	ControllerFull      bool
	ControllerSupported bool
	VRSupported         bool
	VROnly              bool
	ReviewCount         int
	ReviewPercent       int
	ReviewScoreLabel    string
	ReleaseDateUnix     int64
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
