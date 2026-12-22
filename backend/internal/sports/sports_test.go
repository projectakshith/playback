package sports

import (
	"context"
	"errors"
	"testing"
)

func TestMergeChannelsDeduplicatesByName(t *testing.T) {
	got := mergeChannels(
		[]Channel{{ID: "a", Name: "Sky Sports 1", Streams: []string{"https://a"}, Source: "famelack"}},
		[]Channel{{ID: "b", Name: " sky sports 1 ", Source: "nuvio", Resolvable: true}, {ID: "c", Name: "ESPN", Source: "nuvio", Resolvable: true}},
		[]Channel{{ID: "d", Name: "ESPN", Streams: []string{"https://d"}, Source: "iptv-org"}},
	)
	if len(got) != 2 {
		t.Fatalf("expected 2 deduplicated channels, got %+v", got)
	}
	if got[0].Source != "famelack" || got[1].Source != "nuvio" {
		t.Fatalf("priority order should keep earlier sources: %+v", got)
	}
}

func TestNuvioHelpers(t *testing.T) {
	if got := cleanNuvioName("📺 Sky Sports 1"); got != "Sky Sports 1" {
		t.Fatalf("cleanNuvioName = %q", got)
	}
	if got := cleanNuvioEventName("🔴 LIVE: Spain vs Belgium"); got != "Spain vs Belgium" {
		t.Fatalf("cleanNuvioEventName = %q", got)
	}
	if got := nuvioCategory([]string{"BASKETBALL"}); got != "Basketball" {
		t.Fatalf("nuvioCategory = %q", got)
	}
	if got := nuvioCategory([]string{"FOOTBALL"}); got != "Soccer" {
		t.Fatalf("football should merge into Soccer, got %q", got)
	}
	if got := nuvioTournament("🏆 League: VTB United League\n📅 Category: BASKETBALL"); got != "VTB United League" {
		t.Fatalf("nuvioTournament = %q", got)
	}
}

func TestResolveStreamsRejectsUnknownSourceIDs(t *testing.T) {
	c := NewClient()
	for _, id := range []string{"", "movie-693134", "https://evil.example/x", "nuvio_sport_../../etc", "daddy:abc"} {
		if _, err := c.ResolveStreams(context.Background(), id); !errors.Is(err, ErrInvalidStreamID) {
			t.Fatalf("id %q: expected ErrInvalidStreamID, got %v", id, err)
		}
	}
}
