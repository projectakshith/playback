package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds runtime settings for the Playback Go backend.
type Config struct {
	Port           string
	AllowedOrigins []string
	TMDBReadToken  string
	TMDBAPIKey     string
	ProxyImages    bool
	PublicBaseURL  string
	CacheTTL       time.Duration

	// Optional debrid/remux provider (disabled when no key/token is set).
	TorBoxAPIKey        string
	RealDebridToken     string
	DebridTargetQuality int
	DebridPreferRemux   bool
	DebridIndexers      string
}

func Load() Config {
	loadDotEnv(".env")

	port := envOr("PORT", "8080")
	origins := parseList(envOr("ALLOWED_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000"))

	return Config{
		Port:           port,
		AllowedOrigins: origins,
		TMDBReadToken:  strings.TrimSpace(os.Getenv("TMDB_READ_TOKEN")),
		TMDBAPIKey:     strings.TrimSpace(os.Getenv("TMDB_API_KEY")),
		ProxyImages:    envBool("PROXY_IMAGES", true),
		PublicBaseURL:  strings.TrimRight(envOr("PUBLIC_BASE_URL", "http://localhost:"+port), "/"),
		CacheTTL:       3 * time.Hour,

		TorBoxAPIKey:        strings.TrimSpace(os.Getenv("TORBOX_API_KEY")),
		RealDebridToken:     strings.TrimSpace(os.Getenv("REALDEBRID_TOKEN")),
		DebridTargetQuality: envInt("DEBRID_TARGET_QUALITY", 2160),
		DebridPreferRemux:   envBool("DEBRID_PREFER_REMUX", true),
		DebridIndexers:      strings.TrimSpace(os.Getenv("DEBRID_INDEXERS")),
	}
}

func (c Config) HasTMDB() bool {
	return c.TMDBReadToken != "" || c.TMDBAPIKey != ""
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	value := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch value {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func parseList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func envInt(key string, fallback int) int {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 {
		return fallback
	}
	return parsed
}
