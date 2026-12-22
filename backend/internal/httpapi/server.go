package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/playback/backend/internal/anilist"
	"github.com/playback/backend/internal/catalog"
	"github.com/playback/backend/internal/config"
	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
	"github.com/playback/backend/internal/tmdb"
)

// Server bundles HTTP handlers for Playback's images, feed, and playback plan API.
type Server struct {
	cfg      config.Config
	resolver *images.Resolver
	tmdb     *tmdb.Client
	anilist  *anilist.Client
	playback *playback.Service
	seed     []model.MediaTitle
}

func NewServer(cfg config.Config) *Server {
	resolver := images.NewResolver(cfg.ProxyImages, cfg.PublicBaseURL)
	tmdbClient := tmdb.NewClient(cfg.TMDBReadToken, cfg.TMDBAPIKey, resolver, cfg.CacheTTL)
	anilistClient := anilist.NewClient(resolver, cfg.CacheTTL)
	return &Server{
		cfg:      cfg,
		resolver: resolver,
		tmdb:     tmdbClient,
		anilist:  anilistClient,
		playback: playback.NewService(),
		seed:     catalog.Seed(resolver),
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	registerMiddleware(r, s.cfg.AllowedOrigins)

	r.Get("/health", s.handleHealth)

	r.Route("/api", func(api chi.Router) {
		api.Get("/app/home", s.handleHome)
		api.Get("/feed", s.handleFeed)
		api.Get("/anime", s.handleAnime)
		api.Get("/titles", s.handleTitles)
		api.Get("/titles/{id}", s.handleTitleDetail)
		api.Get("/people/{id}", s.handlePersonDetail)
		api.Get("/playback/{id}", s.handlePlaybackPlan)
		api.Get("/search", s.handleSearch)

		api.Route("/images", func(img chi.Router) {
			img.Get("/tmdb/{size}/{file}", s.handleTMDBImage)
			img.Head("/tmdb/{size}/{file}", s.handleTMDBImage)
			img.Get("/anilist", s.handleAniListImage)
			img.Head("/anilist", s.handleAniListImage)
		})
	})

	return r
}

func (s *Server) loadCatalog(ctx context.Context) ([]model.MediaTitle, string) {
	if s.tmdb.Enabled() {
		items, err := s.tmdb.FetchCatalog(ctx)
		if err == nil && len(items) > 0 {
			return items, "tmdb"
		}
		slog.Warn("tmdb catalog fetch failed, falling back to local seed", "error", err)
	}
	return s.seed, "local"
}
