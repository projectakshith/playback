package catalog

import (
	"strconv"
	"strings"

	"github.com/playback/backend/internal/model"
)

// Filter returns items matching optional search query, media kind, and genre.
func Filter(items []model.MediaTitle, query, kind, genre string) []model.MediaTitle {
	q := strings.ToLower(strings.TrimSpace(query))
	k := strings.ToLower(strings.TrimSpace(kind))
	g := strings.ToLower(strings.TrimSpace(genre))

	out := make([]model.MediaTitle, 0, len(items))
	for _, item := range items {
		if k != "" && string(item.Kind) != k {
			continue
		}
		if g != "" && g != "all" && !hasGenre(item, g) {
			continue
		}
		if q != "" {
			haystack := strings.ToLower(item.Title + " " + strings.Join(item.Genres, " ") + " " + strconv.Itoa(item.Year))
			if !strings.Contains(haystack, q) {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}

func hasGenre(item model.MediaTitle, target string) bool {
	for _, genre := range item.Genres {
		if strings.ToLower(genre) == target {
			return true
		}
	}
	return false
}
