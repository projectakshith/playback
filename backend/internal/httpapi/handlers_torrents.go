package httpapi

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/playback/backend/internal/debrid"
	"github.com/playback/backend/internal/playback"
)

// handleTorrentSearch exposes free torrent release search through the
// configured Stremio-style indexers (Torrentio, Comet, ...). It requires no
// debrid account: the client can feed the returned infoHash/fileIdx into the
// local torrentd daemon or any external downloader.
func (s *Server) handleTorrentSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	imdb := strings.TrimSpace(q.Get("imdb"))
	kind := strings.TrimSpace(q.Get("type"))
	titleID := strings.TrimSpace(q.Get("id"))
	season := atoiDefault(q.Get("season"), 0)
	episode := atoiDefault(q.Get("episode"), 0)
	titleHint := strings.TrimSpace(q.Get("title"))
	yearHint := atoiDefault(q.Get("year"), 0)

	if imdb == "" && titleID != "" {
		k, tmdbID, ok := parseTMDBID(titleID)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id (expected movie-<tmdb> or tv-<tmdb>)"})
			return
		}
		kind = k
		resolved, err := s.tmdb.ExternalIMDB(r.Context(), k, tmdbID)
		if err != nil || !strings.HasPrefix(resolved, "tt") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "no imdb id for this title"})
			return
		}
		imdb = resolved
		if titleHint == "" {
			// Knaben searches by title rather than IMDb id. The player passes
			// title/year hints; fall back to cached TMDB details for API callers.
			if detail, detailErr := s.tmdb.FetchTitleDetail(r.Context(), k, tmdbID); detailErr == nil && detail != nil {
				titleHint = strings.TrimSpace(detail.Title.Title)
				if yearHint == 0 {
					yearHint = detail.Title.Year
				}
			}
		}
	}
	if kind == "" {
		kind = "movie"
	}
	if kind != "movie" && kind != "tv" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "type must be movie or tv"})
		return
	}
	if !strings.HasPrefix(imdb, "tt") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "imdb=tt... or id=movie-<tmdb>/tv-<tmdb> required"})
		return
	}
	if kind == "tv" {
		if season <= 0 {
			season = 1
		}
		if episode <= 0 {
			episode = 1
		}
	} else {
		season, episode = 0, 0
	}

	quality := atoiDefault(q.Get("quality"), s.cfg.DebridTargetQuality)
	if quality <= 0 {
		quality = 2160
	}
	preferRemux := q.Get("remux") != "0"
	limit := atoiDefault(q.Get("limit"), 40)
	if limit <= 0 {
		limit = 40
	}
	if limit > 100 {
		limit = 100
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	releases, err := debrid.SearchReleases(
		ctx,
		nil,
		imdb,
		playback.ResolveRequest{Kind: kind, Season: season, Episode: episode, Title: titleHint, Year: yearHint},
		quality,
		preferRemux,
		debrid.ParseIndexers(s.cfg.DebridIndexers),
	)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "torrent indexers unavailable", "detail": err.Error()})
		return
	}
	total := len(releases)
	if len(releases) > limit {
		releases = limitReleasesKeepingIndexerDiversity(releases, limit)
	}
	if releases == nil {
		releases = []debrid.Release{}
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{
		"source":        "torrentio+comet+stremthru+thepiratebay+eztv+yts+knaben",
		"imdbId":        imdb,
		"type":          kind,
		"season":        season,
		"episode":       episode,
		"targetQuality": quality,
		"count":         total,
		"releases":      releases,
	})
}

// limitReleasesKeepingIndexerDiversity trims a ranked release list to limit
// while reserving room for the top two releases from every indexer. This
// keeps faster/more specialized sources (StremThru, TPB, EZTV) visible in the
// player instead of letting one high-volume indexer fill the whole panel.
// Overall score order is preserved.
func limitReleasesKeepingIndexerDiversity(releases []debrid.Release, limit int) []debrid.Release {
	if limit <= 0 || len(releases) <= limit {
		return releases
	}
	chosen := make([]bool, len(releases))
	perIndexer := make(map[string]int)
	picked := 0
	for i, release := range releases {
		if picked >= limit {
			break
		}
		if perIndexer[release.Indexer] >= 2 {
			continue
		}
		chosen[i] = true
		perIndexer[release.Indexer]++
		picked++
	}
	for i := range releases {
		if picked >= limit {
			break
		}
		if chosen[i] {
			continue
		}
		chosen[i] = true
		picked++
	}
	out := make([]debrid.Release, 0, picked)
	for i, release := range releases {
		if chosen[i] {
			out = append(out, release)
		}
	}
	return out
}

func atoiDefault(value string, fallback int) int {
	parsed, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return fallback
	}
	return parsed
}
