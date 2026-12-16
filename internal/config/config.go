package config

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config holds persisted user settings stored in data/config.json.
type Config struct {
	APIKey        string `json:"api_key"`
	SteamID       string `json:"steam_id"`     // Resolved 17-digit SteamID64
	SteamInput    string `json:"steam_input"`  // Raw user input (SteamID64, Vanity name, or Profile URL)
	PersonaName   string `json:"persona_name"` // Display name verified via GetPlayerSummaries
	HideOwned     bool   `json:"hide_owned"`
	Theme         string `json:"theme"` // "dark" (default Steam dark) or "light"
	TrailerWidth  int    `json:"trailer_width,omitempty"`
	TrailerHeight int    `json:"trailer_height,omitempty"`
}

// Load reads config from path. Returns a default Config if the file does not exist.
func Load(path string) (*Config, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &Config{Theme: "dark"}, nil
		}
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return &Config{Theme: "dark"}, err
	}
	if c.Theme != "light" && c.Theme != "dark" {
		c.Theme = "dark"
	}
	return &c, nil
}

// Save writes config to path with user-only permissions where supported.
func Save(path string, c *Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}
