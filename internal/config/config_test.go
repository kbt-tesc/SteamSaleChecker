package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAndSaveConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")

	// Missing file returns default dark config with default NSFW exclusion ON
	empty, err := Load(p)
	if err != nil {
		t.Fatalf("Load missing file failed: %v", err)
	}
	if empty.APIKey != "" || empty.SteamID != "" || empty.HideOwned || empty.Theme != "dark" {
		t.Fatalf("expected default dark config, got %+v", empty)
	}
	if empty.NSFWExclusion != DefaultNSFWExclusion() {
		t.Fatalf("expected default NSFWExclusion ON, got %+v", empty.NSFWExclusion)
	}

	// Legacy config.json without nsfw_exclusion gets DefaultNSFWExclusion automatically
	legacyPath := filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(legacyPath, []byte(`{"theme":"light","hide_owned":true}`), 0o600); err != nil {
		t.Fatalf("write legacy config: %v", err)
	}
	legacy, err := Load(legacyPath)
	if err != nil {
		t.Fatalf("Load legacy config failed: %v", err)
	}
	if legacy.NSFWExclusion != DefaultNSFWExclusion() {
		t.Fatalf("expected default NSFWExclusion for legacy config, got %+v", legacy.NSFWExclusion)
	}

	// Explicitly customized NSFW exclusion (including OFF) must be preserved
	want := &Config{
		APIKey:      "TESTKEY1234567890",
		SteamID:     "76561198012345678",
		SteamInput:  "https://steamcommunity.com/id/example/",
		PersonaName: "TestPlayer",
		HideOwned:   true,
		Theme:       "light",
		NSFWExclusion: NSFWExclusionConfig{
			Configured:          true,
			Enabled:             false,
			ExcludeAdultOnly:    true,
			ExcludeViolenceGore: true,
		},
	}
	if err := Save(p, want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	got, err := Load(p)
	if err != nil {
		t.Fatalf("Load saved config failed: %v", err)
	}
	if *got != *want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
