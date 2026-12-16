package steam

import (
	"context"
	"testing"
)

func TestResolveSteamIDOfflineCases(t *testing.T) {
	cli := NewClient()
	ctx := context.Background()

	id, err := cli.ResolveSteamID(ctx, "", "76561198012345678")
	if err != nil || id != "76561198012345678" {
		t.Fatalf("direct SteamID64 failed: id=%q err=%v", id, err)
	}

	id, err = cli.ResolveSteamID(ctx, "", "https://steamcommunity.com/profiles/76561198012345678/games/?tab=all")
	if err != nil || id != "76561198012345678" {
		t.Fatalf("profile URL extraction failed: id=%q err=%v", id, err)
	}

	if _, err := cli.ResolveSteamID(ctx, "", "https://steamcommunity.com/id/myvanity/"); err == nil {
		t.Fatalf("expected error when resolving vanity URL without API key")
	}
}
