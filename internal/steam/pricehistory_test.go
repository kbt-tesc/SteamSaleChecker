package steam

import (
	"reflect"
	"testing"
)

func TestParseAugmentedSteamPricesAndCompare(t *testing.T) {
	raw := []byte(`{
		"prices": {
			"app/1245620": {
				"lowest": {
					"shop": {"id": 61, "name": "Steam"},
					"price": {"amount": 5544, "amountInt": 5544, "currency": "JPY"},
					"regular": {"amount": 9240, "amountInt": 9240, "currency": "JPY"},
					"cut": 40,
					"timestamp": "2024-12-20T00:14:49+01:00"
				},
				"urls": {
					"history": "https://isthereanydeal.com/game/id:123/history/"
				}
			},
			"app/999999": {
				"lowest": null,
				"urls": {}
			}
		}
	}`)

	got, err := parseAugmentedSteamPrices(raw)
	if err != nil {
		t.Fatalf("parseAugmentedSteamPrices error: %v", err)
	}

	h, ok := got[1245620]
	if !ok || !h.HasData {
		t.Fatalf("expected data for 1245620, got %+v", h)
	}
	if h.LowestPriceYen != 5544 || h.LowestDiscountPct != 40 || h.Currency != "JPY" {
		t.Fatalf("unexpected lowest values: %+v", h)
	}
	if h.FormattedLowestPrice() != "¥5,544" {
		t.Fatalf("unexpected formatted lowest price: %q", h.FormattedLowestPrice())
	}
	if h.RecordedDateLabel() == "" {
		t.Fatalf("expected parsed recorded date")
	}

	// Price comparisons (Steam cents: yen * 100)
	if st := h.CompareCurrent(462000, 50); st != LowStatusNewRecord {
		t.Fatalf("expected LowStatusNewRecord for ¥4,620 vs ¥5,544, got %v", st)
	}
	if st := h.CompareCurrent(554400, 40); st != LowStatusMatch {
		t.Fatalf("expected LowStatusMatch for ¥5,544 vs ¥5,544, got %v", st)
	}
	if st := h.CompareCurrent(646800, 30); st != LowStatusNone {
		t.Fatalf("expected LowStatusNone for ¥6,468 vs ¥5,544, got %v", st)
	}
	if st := h.CompareCurrent(554400, 0); st != LowStatusNone {
		t.Fatalf("expected LowStatusNone when not discounted, got %v", st)
	}

	if hEmpty, ok := got[999999]; !ok || hEmpty.HasData {
		t.Fatalf("expected HasData=false for null lowest, got %+v", hEmpty)
	}
}

func TestBuildCategoryFiltersAndHardwareMatching(t *testing.T) {
	got := buildCategoryFilters(QueryOptions{
		Controller: ControllerFilterFull,
		VR:         VRFilterSupported,
	})
	want := []map[string]any{
		{"categoryids": []int{28}},
		{"categoryids": []int{31, 53, 54}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("buildCategoryFilters mismatch:\ngot:  %#v\nwant: %#v", got, want)
	}

	gotAnyOnly := buildCategoryFilters(QueryOptions{
		Controller: ControllerFilterAny,
		VR:         VRFilterOnly,
	})
	wantAnyOnly := []map[string]any{
		{"categoryids": []int{28, 18}},
		{"categoryids": []int{54}},
	}
	if !reflect.DeepEqual(gotAnyOnly, wantAnyOnly) {
		t.Fatalf("buildCategoryFilters(any+only) mismatch:\ngot:  %#v\nwant: %#v", gotAnyOnly, wantAnyOnly)
	}

	// Verify convertStoreItem extracts Controller & VR flags
	dto := storeItemDTO{
		AppID:   620980,
		Name:    "Beat Saber",
		Visible: true,
	}
	dto.BestPurchaseOption.DiscountPct = 25
	dto.Categories.ControllerCategoryIDs = []int{18}
	dto.Categories.FeatureCategoryIDs = []int{52, 54}
	dto.Platforms.VRSupport.VRHMD = true
	dto.Platforms.VRSupport.VRHMDOnly = true

	item, ok := convertStoreItem(dto, false, false)
	if !ok {
		t.Fatalf("expected convertStoreItem ok")
	}
	if item.ControllerFull || !item.ControllerSupported {
		t.Fatalf("expected partial controller only, got full=%v supported=%v", item.ControllerFull, item.ControllerSupported)
	}
	if !item.VRSupported || !item.VROnly {
		t.Fatalf("expected VR supported & VR only, got supported=%v only=%v", item.VRSupported, item.VROnly)
	}
	if !item.MatchesHardware(ControllerFilterAny, VRFilterOnly) {
		t.Fatalf("expected Beat Saber to match ControllerAny + VROnly")
	}
	if item.MatchesHardware(ControllerFilterFull, VRFilterAll) {
		t.Fatalf("expected partial controller game NOT to match ControllerFull")
	}
}
