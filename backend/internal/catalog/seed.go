package catalog

import (
	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
)

// Seed returns minimal metadata-only fallback entries used when TMDB credentials are absent or in tests.
func Seed(_ *images.Resolver) []model.MediaTitle {
	return []model.MediaTitle{
		{
			ID:          "spider-man-brand-new-day",
			Title:       "Spider-Man: Brand New Day",
			Kind:        model.KindMovie,
			Year:        2026,
			ReleaseDate: "2026-07-31",
			Genres:      []string{"Action", "Adventure"},
			Synopsis:    "Peter Parker starts a new chapter in New York City as Spider-Man.",
			VoteAverage: 7.9,
			VoteCount:   1850,
			Popularity:  180.5,
			Source:      "seed",
		},
		{
			ID:          "dune-part-two",
			Title:       "Dune: Part Two",
			Kind:        model.KindMovie,
			Year:        2024,
			ReleaseDate: "2024-03-01",
			Duration:    "2h 46m",
			Genres:      []string{"Sci-fi", "Adventure"},
			Synopsis:    "Paul Atreides unites with Chani and the Fremen.",
			VoteAverage: 8.4,
			VoteCount:   6800,
			Popularity:  142.2,
			Source:      "seed",
		},
		{
			ID:          "the-batman",
			Title:       "The Batman",
			Kind:        model.KindMovie,
			Year:        2022,
			ReleaseDate: "2022-03-04",
			Duration:    "2h 56m",
			Genres:      []string{"Crime", "Thriller"},
			Synopsis:    "A young Batman investigates a series of murders in Gotham City.",
			VoteAverage: 7.8,
			VoteCount:   10200,
			Popularity:  98.4,
			Source:      "seed",
		},
		{
			ID:          "interstellar",
			Title:       "Interstellar",
			Kind:        model.KindMovie,
			Year:        2014,
			ReleaseDate: "2014-11-07",
			Duration:    "2h 49m",
			Genres:      []string{"Sci-fi", "Adventure"},
			Synopsis:    "A former pilot joins a mission through a wormhole.",
			VoteAverage: 8.5,
			VoteCount:   36100,
			Popularity:  128.0,
			Source:      "seed",
		},
		{
			ID:          "severance",
			Title:       "Severance",
			Kind:        model.KindSeries,
			Year:        2022,
			ReleaseDate: "2022-02-18",
			Genres:      []string{"Thriller", "Sci-fi"},
			Synopsis:    "Employees undergo a procedure separating work and personal memories.",
			VoteAverage: 8.6,
			VoteCount:   1920,
			Popularity:  116.7,
			Source:      "seed",
		},
		{
			ID:          "the-bear",
			Title:       "The Bear",
			Kind:        model.KindSeries,
			Year:        2022,
			ReleaseDate: "2022-06-23",
			Genres:      []string{"Drama", "Comedy"},
			Synopsis:    "A chef returns to Chicago to run his family's restaurant.",
			VoteAverage: 8.3,
			VoteCount:   1480,
			Popularity:  92.3,
			Source:      "seed",
		},
	}
}
