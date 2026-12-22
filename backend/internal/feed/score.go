package feed

import (
	"math"
	"sort"
	"time"

	"github.com/playback/backend/internal/model"
)

const (
	priorRating    = 6.5
	priorVotes     = 50.0
	recentMaxDays  = 720.0
	recentBoost    = 0.5
	popularityGain = 0.6
)

// Score implements the blended Bayesian + popularity + recency ranking formula:
// ((avg*votes + 6.5*50)/(votes+50) - 6.5) + log10(1+popularity)*0.6 + (<=720d ? 0.5 : 0)
func Score(item model.MediaTitle, now time.Time) float64 {
	votes := float64(max(0, item.VoteCount))
	bayesian := (item.VoteAverage*votes+priorRating*priorVotes)/(votes+priorVotes) - priorRating
	pop := math.Log10(1+max(0, item.Popularity)) * popularityGain

	boost := 0.0
	if item.ReleaseDate != "" {
		if rel, err := time.Parse("2006-01-02", item.ReleaseDate); err == nil {
			if now.Sub(rel).Hours()/24 <= recentMaxDays {
				boost = recentBoost
			}
		}
	} else if item.Year > 0 && now.Year()-item.Year <= 2 {
		boost = recentBoost
	}

	return math.Round((bayesian+pop+boost)*1000) / 1000
}

// Rank returns a copy of titles scored and sorted descending.
func Rank(titles []model.MediaTitle, now time.Time) []model.MediaTitle {
	out := make([]model.MediaTitle, len(titles))
	copy(out, titles)
	for i := range out {
		out[i].Score = Score(out[i], now)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].Title < out[j].Title
		}
		return out[i].Score > out[j].Score
	})
	return out
}
