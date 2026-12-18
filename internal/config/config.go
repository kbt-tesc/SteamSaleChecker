package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// NSFWExclusionConfig holds user-configurable NSFW / mature content exclusion flags.
// Applied when performing a new search or fetch (does not retroactively alter already-fetched results).
type NSFWExclusionConfig struct {
	Configured             bool `json:"configured"`
	Enabled                bool `json:"enabled"`
	ExcludeAdultOnly       bool `json:"exclude_adult_only"`
	ExcludeFrequentNudity  bool `json:"exclude_frequent_nudity"`
	ExcludeSomeNudity      bool `json:"exclude_some_nudity"`
	ExcludeViolenceGore    bool `json:"exclude_violence_gore"`
	ExcludeGeneralMature   bool `json:"exclude_general_mature"`
	ExcludeHentaiNSFWTag   bool `json:"exclude_hentai_nsfw_tag"`
	ExcludeSexualNudityTag bool `json:"exclude_sexual_nudity_tag"`
}

// DefaultNSFWExclusion returns the recommended default NSFW exclusion configuration (ON by default).
func DefaultNSFWExclusion() NSFWExclusionConfig {
	return NSFWExclusionConfig{
		Configured:            true,
		Enabled:               true,
		ExcludeAdultOnly:      true,
		ExcludeFrequentNudity: true,
		ExcludeHentaiNSFWTag:  true,
	}
}

// Config holds persisted user settings stored in data/config.json.
type Config struct {
	APIKey        string              `json:"api_key"`
	SteamID       string              `json:"steam_id"`     // Resolved 17-digit SteamID64
	SteamInput    string              `json:"steam_input"`  // Raw user input (SteamID64, Vanity name, or Profile URL)
	PersonaName   string              `json:"persona_name"` // Display name verified via GetPlayerSummaries
	HideOwned     bool                `json:"hide_owned"`
	Theme         string              `json:"theme"` // "dark" (default Steam dark) or "light"
	TrailerWidth  int                 `json:"trailer_width,omitempty"`
	TrailerHeight int                 `json:"trailer_height,omitempty"`
	NSFWExclusion NSFWExclusionConfig `json:"nsfw_exclusion"`
}

// Load reads config from path. Returns a default Config if the file does not exist.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{
				Theme:         "dark",
				NSFWExclusion: DefaultNSFWExclusion(),
			}, nil
		}
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return &Config{
			Theme:         "dark",
			NSFWExclusion: DefaultNSFWExclusion(),
		}, err
	}
	if c.Theme != "light" && c.Theme != "dark" {
		c.Theme = "dark"
	}
	if !c.NSFWExclusion.Configured {
		c.NSFWExclusion = DefaultNSFWExclusion()
	}
	return &c, nil
}

// Save writes config to path with user-only permissions where supported.
func Save(path string, c *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	toSave := *c
	if !toSave.NSFWExclusion.Configured {
		toSave.NSFWExclusion = DefaultNSFWExclusion()
	}
	b, err := json.MarshalIndent(&toSave, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
