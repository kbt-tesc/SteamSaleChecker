package config

import (
	"path/filepath"
	"testing"
)

func TestLoadAndSaveConfig(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")

	// Missing file returns default dark config without error
	empty, err := Load(p)
	if err != nil {
		t.Fatalf("Load missing file failed: %v", err)
	}
	if empty.APIKey != "" || empty.SteamID != "" || empty.HideOwned || empty.Theme != "dark" {
		t.Fatalf("expected default dark config, got %+v", empty)
	}

	want := &Config{
		APIKey:      "TESTKEY1234567890",
		SteamID:     "76561198012345678",
		SteamInput:  "https://steamcommunity.com/id/example/",
		PersonaName: "TestPlayer",
		HideOwned:   true,
		Theme:       "light",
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
