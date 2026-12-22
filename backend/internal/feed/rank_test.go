package feed

import (
	"testing"
	"time"

	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
)

func TestScoreIncludesRecencyBoost(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)

	recent := model.MediaTitle{
		Title:       "Recent Film",
		VoteAverage: 8.0,
		VoteCount:   1000,
		Popularity:  99,
		ReleaseDate: "2026-06-01",
	}
	older := recent
	older.Title = "Older Film"
	older.ReleaseDate = "2018-06-01"

	diff := Score(recent, now) - Score(older, now)
	if diff < 0.49 || diff > 0.51 {
		t.Fatalf("expected ~0.5 recency boost, got diff=%.3f", diff)
	}
}

func TestBuildFeedPagePaginationAndSeenDedupe(t *testing.T) {
	now := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	resolver := images.NewResolver(true, "http://localhost:8080")
	titles := []model.MediaTitle{
		{ID: "a", Title: "A", Kind: model.KindMovie, Year: 2024, Genres: []string{"Sci-fi"}, VoteAverage: 8.4, VoteCount: 200, Popularity: 80, Images: resolver.BuildLocalSet("p", "b", "h", "")},
		{ID: "b", Title: "B", Kind: model.KindSeries, Year: 2022, Genres: []string{"Sci-fi"}, VoteAverage: 8.1, VoteCount: 300, Popularity: 70, Images: resolver.BuildLocalSet("p", "b", "h", "")},
		{ID: "c", Title: "C", Kind: model.KindMovie, Year: 2012, Genres: []string{"Thriller"}, VoteAverage: 8.5, VoteCount: 5000, Popularity: 90, Images: resolver.BuildLocalSet("p", "b", "h", "")},
	}

	page1 := BuildFeedPage(titles, "local", "2026-12-22", 0, 2, map[string]bool{"b": true}, now)
	if len(page1.Shelves) == 0 {
		t.Fatal("expected shelves in page 1")
	}
	for _, shelf := range page1.Shelves {
		for _, item := range shelf.Titles {
			if item.ID == "b" {
				t.Fatalf("expected seen title 'b' to be excluded from shelf %q", shelf.ID)
			}
		}
	}
	if page1.NextCursor == nil {
		t.Fatal("expected nextCursor when more shelves exist")
	}
}
