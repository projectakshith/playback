package playback

import (
	"testing"

	"github.com/playback/backend/internal/model"
)

func TestNormalizeSubtitleLibraryDedupesAndOrders(t *testing.T) {
	provider := []model.SubtitleTrack{
		// Provider order mirrors resolver priority: AniLight first, then
		// AniDap, then Anikoto.
		{ID: "anilight-sub-sub-0", Label: "English", Language: "English", URL: "https://b/en.vtt"},
		{ID: "anilight-sub-sub-0", Label: "Portuguese - Portuguese(Brazil)", Language: "Portuguese - Portuguese(Brazil)", URL: "https://b/ptbr.vtt"},
		{ID: "anidap-sub-sub-0", Label: "English", Language: "en", URL: "https://c/en.vtt"},
		{ID: "anidap-sub-sub-1", Label: "Spanish", Language: "spa", URL: "https://c/es.vtt"},
		{ID: "anidap-sub-sub-2", Label: "Spanish (- Spanish(Latin America))", Language: "spa", URL: "https://c/es-419.vtt"},
		{ID: "anidap-sub-sub-3", Label: "Default", Language: "fil", URL: "https://c/fil.vtt"},
		{ID: "anidap-sub-sub-0", Label: "Portuguese", Language: "por", URL: "https://c/pt.vtt"},
		{ID: "anikoto-sub-sub-0", Label: "Portuguese (- Portuguese(Brazil))", Language: "por", URL: "https://a/ptbr.vtt"},
		{ID: "anikoto-dub-sub-0", Label: "Portuguese (- Portuguese(Brazil))", Language: "por", URL: "https://a/ptbr-dub.vtt"},
		{ID: "anikoto-sub-sub-1", Label: "English (Full Subtitles / English / ASS / FLE)", Language: "eng", URL: "https://a/en-full.vtt"},
		{ID: "anikoto-sub-sub-2", Label: "English (Signs & Songs / English / ASS / FLE)", Language: "eng", URL: "https://a/en-signs.vtt"},
		{ID: "anikoto-sub-sub-3", Label: "English (Full Subtitles (Honorifics) / / ASS / FLE enm)", Language: "eng", URL: "https://a/en-hon.vtt"},
	}
	external := []model.SubtitleTrack{
		{ID: "opensub-eng-0", Label: "OpenSubtitles · English", Language: "eng", URL: "https://sub/opensub-en.vtt"},
		{ID: "subsense-subdl-eng-1", Label: "SubDL · English", Language: "en", URL: "https://sub/subdl-en.vtt"},
		{ID: "opensub-eng-1", Label: "OpenSubtitles · English · HI", Language: "eng", URL: "https://sub/opensub-en-hi.vtt"},
	}

	got := normalizeSubtitleLibrary(provider, external)
	type wantTrack struct {
		label    string
		language string
		url      string
	}
	want := []wantTrack{
		{"English", "en", "https://b/en.vtt"},
		{"OpenSubtitles · English", "en", "https://sub/opensub-en.vtt"},
		{"SubDL · English", "en", "https://sub/subdl-en.vtt"},
		{"English (Honorifics)", "en", "https://a/en-hon.vtt"},
		{"English (Signs & Songs)", "en", "https://a/en-signs.vtt"},
		{"OpenSubtitles · English (SDH)", "en", "https://sub/opensub-en-hi.vtt"},
		{"Spanish", "es", "https://c/es.vtt"},
		{"Spanish (Latin America)", "es-419", "https://c/es-419.vtt"},
		{"Portuguese", "pt", "https://c/pt.vtt"},
		{"Portuguese (Brazil)", "pt-BR", "https://b/ptbr.vtt"},
		{"Filipino", "fil", "https://c/fil.vtt"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d subtitles, want %d:\n%+v", len(got), len(want), got)
	}
	for i, exp := range want {
		if got[i].Label != exp.label || got[i].Language != exp.language || got[i].URL != exp.url {
			t.Errorf("subtitle[%d] = %+v, want label=%q language=%q url=%q", i, got[i], exp.label, exp.language, exp.url)
		}
	}
	// The Filipino track is kept after the preferred languages.
	foundFilipino := false
	for _, track := range got {
		if track.Label == "Filipino" && track.Language == "fil" && track.URL == "https://c/fil.vtt" {
			foundFilipino = true
		}
	}
	if !foundFilipino {
		t.Fatalf("expected Filipino track to be kept: %+v", got)
	}
	ids := map[string]bool{}
	for _, track := range got {
		if ids[track.ID] {
			t.Fatalf("duplicate subtitle id %q", track.ID)
		}
		ids[track.ID] = true
	}
}

func TestNormalizeSubtitleLibraryPrefersExternalDefaultOverProviderVariant(t *testing.T) {
	got := normalizeSubtitleLibrary([]model.SubtitleTrack{
		{ID: "p-signs", Label: "English (Signs & Songs)", Language: "eng", URL: "https://p/signs.vtt"},
	}, []model.SubtitleTrack{
		{ID: "e-default", Label: "OpenSubtitles · English", Language: "eng", URL: "https://e/en.vtt"},
	})
	if len(got) != 2 {
		t.Fatalf("got %d subtitles, want 2", len(got))
	}
	if got[0].URL != "https://e/en.vtt" {
		t.Fatalf("external default English should sort before provider signs variant: %+v", got)
	}
}

func TestDetectSubtitleLanguage(t *testing.T) {
	cases := []struct {
		lang, label string
		code        string
	}{
		{"English", "", "en"},
		{"eng", "", "en"},
		{"Kaizoku · Polaris · Bg", "bg", "bg"},
		{"Português", "", "pt"},
		{"Portuguese - Portuguese(Brazil)", "", "pt-BR"},
		{"Spanish - Spanish(Latin_America)", "", "es-419"},
		{"中文", "", "zh"},
		{"繁体中文", "", "zh-Hant"},
		{"Chinese (Traditional)", "", "zh-Hant"},
		{"spl", "", "es-419"},
		{"zht", "", "zh-Hant"},
		{"Bosnian", "", "bs"},
		{"اُردُو", "", "ur"},
		{"বাংলা", "", "bn"},
		{"ਪੰਜਾਬੀ", "", "pa"},
		{"Default", "Default", ""},
	}
	for _, tc := range cases {
		got, ok := detectSubtitleLanguage(tc.lang, tc.label)
		if tc.code == "" {
			// Unknown labels are still handled by normalizeSubtitleLibrary;
			// detection itself may be false.
			if ok && got.code == "" {
				t.Errorf("detectSubtitleLanguage(%q,%q) returned empty code with ok", tc.lang, tc.label)
			}
			continue
		}
		if !ok || got.code != tc.code {
			t.Errorf("detectSubtitleLanguage(%q,%q) = %q,%v want %q", tc.lang, tc.label, got.code, ok, tc.code)
		}
	}
	// Raw language "fil" gives Filipino even when the label is "Default".
	got, ok := detectSubtitleLanguage("fil", "Default")
	if !ok || got.code != "fil" {
		t.Fatalf("fil/Default = %q,%v want fil", got.code, ok)
	}
}

func TestNormalizeSubtitleLibraryHindiNotMarkedSDH(t *testing.T) {
	got := normalizeSubtitleLibrary([]model.SubtitleTrack{
		{ID: "p-hi", Label: "Hindi", Language: "hi", URL: "https://p/hi.vtt"},
	}, []model.SubtitleTrack{
		{ID: "e-hi", Label: "OpenSubtitles · Hindi", Language: "hin", URL: "https://e/hi.vtt"},
	})
	if len(got) != 2 {
		t.Fatalf("got %d subtitles, want 2", len(got))
	}
	for _, track := range got {
		if track.Label != "Hindi" && track.Label != "OpenSubtitles · Hindi" {
			t.Errorf("unexpected Hindi label %q", track.Label)
		}
		if track.Language != "hi" {
			t.Errorf("unexpected Hindi language %q", track.Language)
		}
	}
}
