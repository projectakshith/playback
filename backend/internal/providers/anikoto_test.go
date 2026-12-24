package providers

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestDecryptMegaPlayEnc(t *testing.T) {
	const enc = "wdeBruh3qqn_i5wUNnyaPeszCWOSwpWUeahtm-fVxGahoQRML1XmwzIWfg9Sn203CE-jQPCEcG9SO_Th6em2VtnNhsp4csJEUhSGe1RFfCQBwmPhl3DG49fldukTmlf22M4dW9QyWh9WSTTaEnTpJdngZACPmMDsJChW-FKwA9s"
	got, err := decryptMegaPlayEnc(enc)
	if err != nil {
		t.Fatalf("decryptMegaPlayEnc failed: %v", err)
	}
	want := "https://fetch1.nexabloom.top/anime/6a07c2cd3a15b9a294e4a8bce65e472a/77032534528648d5f6b10723d0209314/master.m3u8"
	if !strings.Contains(string(got), want) {
		t.Fatalf("decrypted payload %q does not contain %q", got, want)
	}
}

func TestDecryptMegaPlayEncRejectsBadPayload(t *testing.T) {
	if _, err := decryptMegaPlayEnc("not-a-valid-ciphertext"); err == nil {
		t.Fatal("expected invalid ciphertext to fail")
	}
	if _, err := decryptMegaPlayEnc(base64.RawURLEncoding.EncodeToString([]byte("short"))); err == nil {
		t.Fatal("expected non-block payload to fail")
	}
}

func TestScoreAnikotoCandidate(t *testing.T) {
	titles := anikotoTitles{
		id: 171018, idMal: 57334,
		english: "DAN DA DAN", romaji: "Dandadan", native: "ダンダダン",
		year: 2024, format: "TV",
	}
	exact := scoreAnikotoCandidate(anikotoSearchItem{
		name: "Dandadan", jp: "Dandadan", meta: []string{"PG-13", "8.75", "TV", "2024"},
	}, titles)
	sequel := scoreAnikotoCandidate(anikotoSearchItem{
		name: "Dan Da Dan Season 2", jp: "Dandadan 2nd Season", meta: []string{"R", "8.55", "TV", "2025"},
	}, titles)
	if exact <= sequel {
		t.Fatalf("exact title should outrank sequel: exact=%d sequel=%d", exact, sequel)
	}
	unrelated := scoreAnikotoCandidate(anikotoSearchItem{
		name: "Wandance", jp: "Wandance", meta: []string{"PG-13", "6.35", "TV", "2025"},
	}, titles)
	if exact <= unrelated {
		t.Fatalf("exact title should outrank unrelated title: exact=%d unrelated=%d", exact, unrelated)
	}
}

func TestInferLanguageCode(t *testing.T) {
	cases := map[string]string{
		"English": "eng",
		"English (Full Subtitles / English / ASS / FLE)": "eng",
		"Arabic (- CR)":               "ara",
		"Portuguese (- Brazilian CR)": "por",
		"Spanish":                     "spa",
		"":                            "",
	}
	for label, want := range cases {
		if got := inferLanguageCode(label); got != want {
			t.Errorf("inferLanguageCode(%q) = %q, want %q", label, got, want)
		}
	}
}

func TestAnikotoEpisodeParsing(t *testing.T) {
	html := `<a data-id="1" data-num="1" data-slug="1" data-mal="57334" data-sub="1" data-dub="1" data-ids="abc">1</a>` +
		`<a data-id="2" data-num="12" data-slug="12" data-mal="57334" data-sub="1" data-dub="0" data-ids="xyz">12</a>`
	matches := anikotoAnchorRe.FindAllStringSubmatch(html, -1)
	if len(matches) != 2 {
		t.Fatalf("expected 2 anchors, got %d", len(matches))
	}
}
