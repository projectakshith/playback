package images

import (
	"strings"
	"testing"
)

func TestTMDBURLAndValidation(t *testing.T) {
	r := NewResolver(true, "http://localhost:8080")

	got := r.TMDBURL(SizePosterCard, "/abc123.jpg")
	want := "http://localhost:8080/api/images/tmdb/w342/abc123.jpg"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	if bad := r.TMDBURL("w999", "abc123.jpg"); bad != "" {
		t.Fatalf("expected invalid size to be rejected, got %q", bad)
	}
	if bad := r.TMDBURL(SizePosterCard, "../etc/passwd.jpg"); bad != "" {
		t.Fatalf("expected traversal path to be rejected, got %q", bad)
	}

	direct := NewResolver(false, "http://localhost:8080")
	if got := direct.TMDBURL(SizeHero, "/dune.jpg"); !strings.HasPrefix(got, "https://image.tmdb.org/t/p/w1280/dune.jpg") {
		t.Fatalf("unexpected direct url: %q", got)
	}
}

func TestAniListAllowlist(t *testing.T) {
	r := NewResolver(true, "http://localhost:8080")

	valid := "https://s4.anilist.co/file/anilistcdn/media/anime/banner/12345-abcDEF.jpg"
	if got := r.AniListURL(valid); !strings.Contains(got, "/api/images/anilist?url=") {
		t.Fatalf("expected proxied AniList url, got %q", got)
	}

	if bad := r.AniListURL("https://evil.example.com/file/anilistcdn/media/anime/banner/1.jpg"); bad != "" {
		t.Fatalf("expected non-AniList host to be rejected, got %q", bad)
	}
}
