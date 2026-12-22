package httpapi

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/playback/backend/internal/catalog"
	"github.com/playback/backend/internal/feed"
	"github.com/playback/backend/internal/model"
)

func (s *Server) handleTitles(w http.ResponseWriter, r *http.Request) {
	items, source := s.loadCatalog(r.Context())
	q := r.URL.Query()

	ranked := feed.Rank(items, time.Now())
	filtered := catalog.Filter(ranked, "", q.Get("kind"), q.Get("genre"))

	writeJSON(w, http.StatusOK, map[string]any{
		"source": source,
		"total":  len(filtered),
		"titles": filtered,
	})
}

func (s *Server) handleTitleDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	now := time.Now()

	// Live AniList lookup for anime-<id> cards.
	if strings.HasPrefix(id, "anime-") {
		animeItems, err := s.anilist.FetchTrending(r.Context())
		var animeItem *model.MediaTitle
		if err == nil {
			for i := range animeItems {
				if animeItems[i].ID == id {
					animeItem = &animeItems[i]
					break
				}
			}
		}
		if animeItem == nil {
			if rawID, convErr := strconv.Atoi(strings.TrimPrefix(id, "anime-")); convErr == nil && rawID > 0 {
				if fetched, fetchErr := s.anilist.FetchByID(r.Context(), rawID); fetchErr == nil {
					animeItem = fetched
				}
			}
		}
		if animeItem != nil {
			item := *animeItem
			item.Score = feed.Score(item, now)
			related := feed.Related(item, animeItems, 4, now)
			writeJSON(w, http.StatusOK, model.TitleDetailResponse{
				Title:   item,
				Related: related,
				Source:  "anilist",
			})
			return
		}
	}

	// Full live TMDB lookup for any movie-<id> or tv-<id> route.
	if s.tmdb.Enabled() {
		if kind, tmdbID, ok := parseTMDBID(id); ok {
			detail, err := s.tmdb.FetchTitleDetail(r.Context(), kind, tmdbID)
			if err == nil && detail != nil {
				detail.Title.Score = feed.Score(detail.Title, now)
				w.Header().Set("Cache-Control", "public, max-age=300, stale-while-revalidate=3600")
				writeJSON(w, http.StatusOK, detail)
				return
			}
			slog.Warn("tmdb title detail fetch failed", "id", id, "error", err)
		}
	}

	items, source := s.loadCatalog(r.Context())
	for _, item := range items {
		if item.ID == id {
			item.Score = feed.Score(item, now)
			writeJSON(w, http.StatusOK, model.TitleDetailResponse{
				Title:   item,
				Related: feed.Related(item, items, 4, now),
				Source:  source,
			})
			return
		}
	}

	writeJSON(w, http.StatusNotFound, map[string]string{"error": "title not found"})
}

func (s *Server) handlePersonDetail(w http.ResponseWriter, r *http.Request) {
	if !s.tmdb.Enabled() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "tmdb credentials required for person profiles"})
		return
	}
	personID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil || personID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid person id"})
		return
	}

	person, err := s.tmdb.FetchPerson(r.Context(), personID)
	if err != nil || person == nil {
		slog.Warn("tmdb person fetch failed", "personId", personID, "error", err)
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "person not found"})
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=600, stale-while-revalidate=86400")
	writeJSON(w, http.StatusOK, person)
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	rawQuery := strings.TrimSpace(q.Get("q"))
	query := strings.ToLower(rawQuery)
	kind := q.Get("kind")
	genre := q.Get("genre")

	if rawQuery != "" && s.tmdb.Enabled() {
		live, err := s.tmdb.Search(r.Context(), rawQuery)
		if err != nil {
			slog.Warn("tmdb search failed, falling back to cached catalog", "query", rawQuery, "error", err)
		} else {
			filtered := catalog.Filter(live, "", kind, genre)
			w.Header().Set("Cache-Control", "public, max-age=120, stale-while-revalidate=600")
			writeJSON(w, http.StatusOK, map[string]any{
				"source": "tmdb",
				"query":  query,
				"total":  len(filtered),
				"titles": filtered,
			})
			return
		}
	}

	items, source := s.loadCatalog(r.Context())
	ranked := feed.Rank(items, time.Now())
	results := catalog.Filter(ranked, query, kind, genre)

	writeJSON(w, http.StatusOK, map[string]any{
		"source": source,
		"query":  query,
		"total":  len(results),
		"titles": results,
	})
}

func parseTMDBID(raw string) (string, int, bool) {
	kind, idPart, ok := strings.Cut(raw, "-")
	if !ok || (kind != "movie" && kind != "tv") {
		return "", 0, false
	}
	id, err := strconv.Atoi(idPart)
	if err != nil || id <= 0 {
		return "", 0, false
	}
	return kind, id, true
}

func (s *Server) handleTitleSeason(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	seasonNumber, err := strconv.Atoi(chi.URLParam(r, "season"))
	if err != nil || seasonNumber < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid season"})
		return
	}
	kind, tmdbID, ok := parseTMDBID(id)
	if !ok || kind != "tv" {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "season not found"})
		return
	}
	episodes, err := s.tmdb.FetchSeason(r.Context(), tmdbID, seasonNumber)
	if err != nil {
		slog.Warn("tmdb season fetch failed", "id", id, "season", seasonNumber, "error", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "season unavailable"})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSON(w, http.StatusOK, map[string]any{
		"season":   seasonNumber,
		"episodes": episodes,
	})
}
