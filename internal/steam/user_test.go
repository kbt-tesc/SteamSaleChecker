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

func TestContentExclusionAndMatureScreenshotSkipping(t *testing.T) {
	ex := ContentExclusion{
		Enabled:               true,
		ExcludeAdultOnly:      true,
		ExcludeFrequentNudity: true,
		ExcludeHentaiNSFWTag:  true,
	}
	if !ex.IsActive() || ex.ActiveRuleCount() != 3 {
		t.Fatalf("expected 3 active rules, got active=%v count=%d", ex.IsActive(), ex.ActiveRuleCount())
	}
	if !ex.MatchesExcluded([]int{ContentDescriptorAdultOnlySexual}, nil) {
		t.Fatalf("expected descriptor 3 to match exclusion")
	}
	if !ex.MatchesExcluded(nil, []int{TagIDHentai}) {
		t.Fatalf("expected Hentai tag to match exclusion")
	}
	if ex.MatchesExcluded([]int{ContentDescriptorFrequentViolence, ContentDescriptorAnyMature}, []int{122}) {
		t.Fatalf("did not expect violence/general mature to match default NSFW exclusion")
	}

	disabled := ex
	disabled.Enabled = false
	if disabled.IsActive() || disabled.MatchesExcluded([]int{ContentDescriptorAdultOnlySexual}, []int{TagIDHentai}) {
		t.Fatalf("disabled exclusion must never match")
	}

	// Verify convertStoreItem skips mature_content_screenshots when skipMatureScreenshots=true
	var dto storeItemDTO
	dto.AppID = 777
	dto.Name = "Test"
	dto.Visible = true
	dto.ContentDescriptorIDs = []int{1, 5}
	dto.BestPurchaseOption.DiscountPct = 50
	dto.Screenshots.AllAges = []struct {
		Filename string `json:"filename"`
		Ordinal  int    `json:"ordinal"`
	}{{Filename: "ss_safe.jpg", Ordinal: 0}}
	dto.Screenshots.Mature = []struct {
		Filename string `json:"filename"`
		Ordinal  int    `json:"ordinal"`
	}{{Filename: "ss_mature.jpg", Ordinal: 1}}

	safeItem, ok := convertStoreItem(dto, false, true)
	if !ok || len(safeItem.Screenshots) != 1 || len(safeItem.ContentDescriptorIDs) != 2 {
		t.Fatalf("expected only 1 safe screenshot and 2 descriptor IDs, got %+v", safeItem)
	}
	fullItem, ok := convertStoreItem(dto, false, false)
	if !ok || len(fullItem.Screenshots) != 2 {
		t.Fatalf("expected 2 screenshots when skipMatureScreenshots=false, got %+v", fullItem.Screenshots)
	}
}
