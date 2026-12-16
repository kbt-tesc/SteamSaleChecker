//go:build live

package jpdev_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"steam-sale-checker/internal/jpdev"
	"steam-sale-checker/internal/steam"
)

func TestLiveClassificationSample(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// Pre-populate workspace data/wikidata_cache.json so the GUI starts with Wikidata ready!
	dataDir := filepath.Join("..", "..", "data")
	cls := jpdev.NewClassifier(dataDir)

	t.Log("Syncing Wikidata...")
	wd, err := jpdev.SyncWikidata(ctx)
	if err != nil {
		t.Fatalf("SyncWikidata failed: %v", err)
	}
	if err := cls.SetWikidata(wd); err != nil {
		t.Fatalf("SetWikidata failed: %v", err)
	}
	t.Logf("Wikidata synced: JPAppIDs=%d, ForeignAppIDs=%d, JPDevNames=%d, ForeignDevNames=%d",
		len(wd.JPAppIDs), len(wd.ForeignAppIDs), len(wd.JPDevNames), len(wd.ForeignDevNames))

	// Regression check: Undertale (391540) and Deltarune (1671210) must NOT be in JPAppIDs and must classify as Foreign.
	for _, appID := range []int{391540, 1671210} {
		if wd.JPAppIDs[appID] {
			t.Errorf("AppID %d should NOT be in JPAppIDs after mixed-dev exclusion", appID)
		}
		got := cls.Classify(appID, []string{"tobyfox"}, []string{"tobyfox"})
		if got.Origin != jpdev.OriginForeign {
			t.Errorf("AppID %d (tobyfox) classified as %v (%s), want FOREIGN", appID, got.Origin, got.Reason)
		} else {
			t.Logf("Verified AppID %d (tobyfox) -> %s (%s)", appID, got.Origin.LabelJP(), got.Reason)
		}
	}

	cli := steam.NewClient()
	res, err := cli.QueryDiscountedGames(ctx, steam.QueryOptions{
		Start:              0,
		Count:              100,
		Sort:               10,
		MinDiscountPercent: 1,
	})
	if err != nil {
		t.Fatalf("QueryDiscountedGames failed: %v", err)
	}
	t.Logf("Fetched %d discounted games (total matching on Steam: %d)", len(res.Items), res.TotalMatching)

	counts := map[jpdev.Origin]int{}
	jpPubExcluded := 0

	for _, g := range res.Items {
		r := cls.Classify(g.AppID, g.Developers, g.Publishers)
		counts[r.Origin]++
		if r.Origin == jpdev.OriginForeign && r.HasJPPublisherNote {
			jpPubExcluded++
		}
		if r.Origin == jpdev.OriginJP || r.HasJPPublisherNote {
			fmt.Printf("[%s] %-36s | %s -> %s (-%d%%) | Dev: %s | Pub: %s | %s\n",
				r.Origin.LabelJP(), g.Name, g.FormattedOriginal, g.FormattedFinal, g.DiscountPercent,
				strings.Join(g.Developers, ", "), strings.Join(g.Publishers, ", "), r.Reason)
		}
	}

	t.Logf("Summary (top %d deals): JP=%d, Foreign=%d (JP-Pub excluded=%d), Unknown=%d",
		len(res.Items), counts[jpdev.OriginJP], counts[jpdev.OriginForeign], jpPubExcluded, counts[jpdev.OriginUnknown])
}
