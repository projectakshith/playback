package httpapi

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/playback/backend/internal/anilist"
	"github.com/playback/backend/internal/catalog"
	"github.com/playback/backend/internal/config"
	"github.com/playback/backend/internal/debrid"
	"github.com/playback/backend/internal/images"
	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
	"github.com/playback/backend/internal/providers"
	"github.com/playback/backend/internal/sports"
	"github.com/playback/backend/internal/streamproxy"
	"github.com/playback/backend/internal/subtitles"
	"github.com/playback/backend/internal/tmdb"
)

// streamProxyPath is intentionally excluded from the API timeout/compression
// middleware because media playlists and segments can be large and long-lived.
const streamProxyPath = "/api/playback/proxy"

// Server bundles HTTP handlers for Playback's images, feed, and playback plan API.
type Server struct {
	cfg         config.Config
	resolver    *images.Resolver
	tmdb        *tmdb.Client
	anilist     *anilist.Client
	playback    *playback.Service
	streamProxy *streamproxy.Proxy
	subtitles   *subtitles.Service
	sports      *sports.Client
	seed        []model.MediaTitle
}

func NewServer(cfg config.Config) *Server {
	resolver := images.NewResolver(cfg.ProxyImages, cfg.PublicBaseURL)
	tmdbClient := tmdb.NewClient(cfg.TMDBReadToken, cfg.TMDBAPIKey, resolver, cfg.CacheTTL)
	anilistClient := anilist.NewClient(resolver, cfg.CacheTTL)

	debridResolver := debrid.New(debrid.Config{
		TorBoxAPIKey:    cfg.TorBoxAPIKey,
		RealDebridToken: cfg.RealDebridToken,
		TargetQuality:   cfg.DebridTargetQuality,
		PreferRemux:     cfg.DebridPreferRemux,
		Indexers:        debrid.ParseIndexers(cfg.DebridIndexers),
		IMDbLookup:      tmdbClient.ExternalIMDB,
	})

	// Provider priority: optional debrid (remux/cached torrents) first when
	// configured, then verified scraped providers, then single-source ones.
	playbackService := playback.NewService(
		providers.NewAniLight(),
		providers.NewAnikoto(),
		providers.NewAniDap(),
		debridResolver,
		providers.NewPunkflix(),
		providers.NewCyneva(),
		providers.NewKaizoku(),
		providers.NewPlayAPI(),
		providers.NewMovenerds(),
		providers.NewNovaHD(),
		providers.NewMovix(),
		providers.NewRivo(),
		providers.NewYenime(),
		providers.NewFlikhub(),
	)
	subtitleService := subtitles.New(cfg.PublicBaseURL)
	playbackService.SetSubtitleResolver(subtitleService)
	playbackService.SetIMDbResolver(tmdbClient)

	return &Server{
		cfg:         cfg,
		resolver:    resolver,
		tmdb:        tmdbClient,
		anilist:     anilistClient,
		playback:    playbackService,
		streamProxy: streamproxy.New(cfg.PublicBaseURL),
		subtitles:   subtitleService,
		sports:      sports.NewClient(),
		seed:        catalog.Seed(resolver),
	}
}

// WarmSports starts warming the sports snapshot cache in the background.
func (s *Server) WarmSports() {
	s.sports.Warm()
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	registerMiddleware(r, s.cfg.AllowedOrigins)

	r.Get("/health", s.handleHealth)

	r.Route("/api", func(api chi.Router) {
		api.Get("/app/home", s.handleHome)
		api.Get("/sports", s.handleSports)
		api.Get("/sports/streams", s.handleSportsStreams)
		api.Get("/torrents/search", s.handleTorrentSearch)
		api.Get("/feed", s.handleFeed)
		api.Get("/hub/{section}", s.handleHub)
		api.Get("/anime", s.handleAnime)
		api.Get("/titles", s.handleTitles)
		api.Get("/titles/{id}/seasons/{season}", s.handleTitleSeason)
		api.Get("/titles/{id}", s.handleTitleDetail)
		api.Get("/people/{id}", s.handlePersonDetail)
		api.Get("/playback/providers", s.handlePlaybackProviders)
		api.Get("/playback/events/{id}", s.handlePlaybackEvents)
		api.Get("/playback/proxy", s.handleStreamProxy)
		api.Head("/playback/proxy", s.handleStreamProxy)
		api.Get("/subtitles/proxy", s.subtitles.ServeProxy)
		api.Head("/subtitles/proxy", s.subtitles.ServeProxy)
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
