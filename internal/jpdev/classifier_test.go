package jpdev

import (
	"testing"
)

func TestClassifierCoreCases(t *testing.T) {
	c := NewClassifier(t.TempDir())

	tests := []struct {
		name           string
		appID          int
		devs           []string
		pubs           []string
		wantOrigin     Origin
		wantJPPubNote  bool
	}{
		{
			name:          "Japanese AAA developer with JP publisher",
			appID:         1245620,
			devs:          []string{"FromSoftware, Inc."},
			pubs:          []string{"FromSoftware, Inc.", "Bandai Namco Entertainment"},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "Japanese Publisher x Foreign Developer MUST be excluded (Square Enix / Crystal Dynamics)",
			appID:         203160,
			devs:          []string{"Crystal Dynamics"},
			pubs:          []string{"Square Enix"},
			wantOrigin:    OriginForeign,
			wantJPPubNote: true,
		},
		{
			name:          "Japanese Publisher x Foreign Developer MUST be excluded (SEGA / Creative Assembly)",
			appID:         1142710,
			devs:          []string{"CREATIVE ASSEMBLY"},
			pubs:          []string{"SEGA"},
			wantOrigin:    OriginForeign,
			wantJPPubNote: true,
		},
		{
			name:          "Japanese Publisher x Foreign Developer MUST be excluded (Bandai Namco / Tarsier)",
			appID:         424840,
			devs:          []string{"Tarsier Studios"},
			pubs:          []string{"Bandai Namco Entertainment"},
			wantOrigin:    OriginForeign,
			wantJPPubNote: true,
		},
		{
			name:          "Japanese developer with Katakana/Hiragana name",
			appID:         999991,
			devs:          []string{"スタジオもぐら"},
			pubs:          []string{"スタジオもぐら"},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "Japanese corporate suffix (株式会社)",
			appID:         999992,
			devs:          []string{"株式会社テスト制作"},
			pubs:          []string{"PLAYISM"},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "Chinese studio must NOT be falsely classified as JP",
			appID:         999993,
			devs:          []string{"上海星辰工作室"},
			pubs:          []string{"PLAYISM"},
			wantOrigin:    OriginForeign,
			wantJPPubNote: true,
		},
		{
			name:          "Kanji-only ambiguous developer stays Unknown",
			appID:         999994,
			devs:          []string{"白龍社"},
			pubs:          []string{"白龍社"},
			wantOrigin:    OriginUnknown,
			wantJPPubNote: false,
		},
		{
			name:          "Japanese developer co-credited with foreign porting studio stays JP",
			appID:         999995,
			devs:          []string{"CAPCOM Co., Ltd.", "QLOC"},
			pubs:          []string{"CAPCOM Co., Ltd."},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "English-named Japanese indie in builtin dict",
			appID:         2653790,
			devs:          []string{"KOTAKE CREATE"},
			pubs:          []string{"KOTAKE CREATE"},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "Space-less foreign indie tobyfox matches Toby Fox (Undertale)",
			appID:         391540,
			devs:          []string{"tobyfox"},
			pubs:          []string{"tobyfox"},
			wantOrigin:    OriginForeign,
			wantJPPubNote: false,
		},
		{
			name:          "Space variant From Software matches FromSoftware",
			appID:         570940,
			devs:          []string{"From Software"},
			pubs:          []string{"Bandai Namco Entertainment"},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "Localization house 8-4 alone must not override foreign developer",
			appID:         391540,
			devs:          []string{"tobyfox", "8-4"},
			pubs:          []string{"tobyfox"},
			wantOrigin:    OriginForeign,
			wantJPPubNote: false,
		},
		{
			name:          "HTML entity &amp; in JP developer name matches builtin dict (Rabbit & Bear Studios)",
			appID:         1658280,
			devs:          []string{"Rabbit &amp; Bear Studios"},
			pubs:          []string{"505 Games"},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "Double-encoded &amp;amp; and full-width ＆ match builtin dict",
			appID:         1658281,
			devs:          []string{"Rabbit &amp;amp; Bear Studios"},
			pubs:          []string{"505 Games"},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "HTML entity &#39; in JP developer name matches builtin dict (Chilla's Art)",
			appID:         1557740,
			devs:          []string{"Chilla&#39;s Art"},
			pubs:          []string{"Chilla&#39;s Art"},
			wantOrigin:    OriginJP,
			wantJPPubNote: false,
		},
		{
			name:          "HTML entity &#39; in Foreign developer name matches builtin dict (DON'T NOD)",
			appID:         319630,
			devs:          []string{"DON&#39;T NOD"},
			pubs:          []string{"Square Enix"},
			wantOrigin:    OriginForeign,
			wantJPPubNote: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := c.Classify(tc.appID, tc.devs, tc.pubs)
			if got.Origin != tc.wantOrigin {
				t.Errorf("Origin = %v (reason: %s), want %v", got.Origin, got.Reason, tc.wantOrigin)
			}
			if got.HasJPPublisherNote != tc.wantJPPubNote {
				t.Errorf("HasJPPublisherNote = %v, want %v (reason: %s)", got.HasJPPublisherNote, tc.wantJPPubNote, got.Reason)
			}
			if got.Source == "" || len(got.Trace) == 0 {
				t.Errorf("expected non-empty Source and Trace, got source=%q trace=%v", got.Source, got.Trace)
			}
		})
	}
}

func TestClassifierManualOverride(t *testing.T) {
	dir := t.TempDir()
	c := NewClassifier(dir)

	if got := c.Classify(1, []string{"Mystery Indie Dev"}, []string{"PLAYISM"}); got.Origin != OriginUnknown {
		t.Fatalf("expected Unknown initially, got %v", got.Origin)
	}

	if err := c.SetOverride("Mystery Indie Dev", OriginJP); err != nil {
		t.Fatalf("SetOverride failed: %v", err)
	}

	// Reload from disk to verify persistence
	c2 := NewClassifier(dir)
	got := c2.Classify(1, []string{"Mystery Indie Dev"}, []string{"PLAYISM"})
	if got.Origin != OriginJP {
		t.Fatalf("expected JP after override reload, got %v (%s)", got.Origin, got.Reason)
	}
}
