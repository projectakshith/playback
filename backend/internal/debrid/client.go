// Package debrid resolves cached torrent releases into browser/native playable
// URLs through a debrid provider (TorBox, Real-Debrid). It is an optional
// source resolver: when no API key/token is configured it stays disabled and
// the rest of the playback pipeline is unchanged.
package debrid

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"

// IMDbLookup maps a TMDB movie/tv id to its IMDb id (tt...).
type IMDbLookup func(ctx context.Context, kind string, tmdbID int) (string, error)

// Config configures the optional debrid resolver.
type Config struct {
	TorBoxAPIKey    string
	RealDebridToken string
	TargetQuality   int
	PreferRemux     bool
	Indexers        []Indexer
	IMDbLookup      IMDbLookup
}

// Client implements playback.SourceResolver for cached torrent/debrid sources.
type Client struct {
	torboxKey       string
	realDebridToken string
	targetQuality   int
	preferRemux     bool
	indexers        []Indexer
	imdbLookup      IMDbLookup
	torboxBase      string
	http            *http.Client
}

func New(cfg Config) *Client {
	target := cfg.TargetQuality
	if target <= 0 {
		target = 2160
	}
	return &Client{
		torboxKey:       strings.TrimSpace(cfg.TorBoxAPIKey),
		realDebridToken: strings.TrimSpace(cfg.RealDebridToken),
		targetQuality:   target,
		preferRemux:     cfg.PreferRemux,
		indexers:        cfg.Indexers,
		imdbLookup:      cfg.IMDbLookup,
		torboxBase:      torboxBase,
		http: &http.Client{
			Timeout: 20 * time.Second,
		},
	}
}

// Enabled reports whether at least one debrid provider is configured. The
// playback service skips disabled resolvers without surfacing them as failures.
func (c *Client) Enabled() bool {
	return c.torboxKey != "" || c.realDebridToken != ""
}

func (c *Client) Name() string { return "debrid" }

func (c *Client) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	if !c.Enabled() {
		return nil, nil, fmt.Errorf("%w: debrid not configured", playback.ErrNoSources)
	}
	if req.Kind != "movie" && req.Kind != "tv" {
		return nil, nil, fmt.Errorf("%w: debrid supports movies and tv", playback.ErrNoSources)
	}
	if c.imdbLookup == nil {
		return nil, nil, fmt.Errorf("%w: no imdb lookup configured", playback.ErrNoSources)
	}
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()

	imdbID, err := c.imdbLookup(ctx, req.Kind, req.ID)
	if err != nil || !strings.HasPrefix(imdbID, "tt") {
		return nil, nil, fmt.Errorf("%w: no imdb id for tmdb %d", playback.ErrNoSources, req.ID)
	}
	releases, err := c.searchIndexers(ctx, imdbID, req)
	if err != nil {
		return nil, nil, err
	}
	if len(releases) == 0 {
		return nil, nil, fmt.Errorf("%w: no torrent releases for %s", playback.ErrNoSources, imdbID)
	}

	var sources []model.StreamSource
	var lastErr error

	if c.torboxKey != "" {
		torboxSources, err := c.resolveTorBox(ctx, req, releases)
		if err != nil {
			lastErr = err
		}
		sources = append(sources, torboxSources...)
	}
	if len(sources) == 0 && c.realDebridToken != "" {
		rdSources, err := c.resolveRealDebrid(ctx, req, releases)
		if err != nil {
			lastErr = err
		}
		sources = append(sources, rdSources...)
	}

	if len(sources) == 0 {
		if lastErr != nil {
			return nil, nil, lastErr
		}
		return nil, nil, fmt.Errorf("%w: no cached debrid release", playback.ErrNoSources)
	}
	return sources, nil, nil
}

func (c *Client) resolveTorBox(ctx context.Context, req playback.ResolveRequest, releases []Release) ([]model.StreamSource, error) {
	limit := len(releases)
	if limit > 15 {
		limit = 15
	}
	hashes := make([]string, 0, limit)
	for _, release := range releases[:limit] {
		hashes = append(hashes, release.InfoHash)
	}
	cached, err := c.torboxCheckCached(ctx, hashes)
	if err != nil {
		return nil, err
	}
	if len(cached) == 0 {
		return nil, nil
	}

	var lastErr error
	attempts := 0
	for _, release := range releases[:limit] {
		item, ok := cached[strings.ToLower(release.InfoHash)]
		if !ok {
			continue
		}
		if attempts >= 3 {
			break
		}
		attempts++

		torrentID, _, err := c.torboxCreateTorrent(ctx, release.InfoHash)
		if err != nil {
			lastErr = err
			continue
		}
		torrent, err := c.torboxWaitForTorrent(ctx, torrentID)
		if err != nil {
			lastErr = err
			continue
		}
		files := torrent.Files
		if len(files) == 0 {
			files = item.Files
		}
		file, ok := pickCachedFile(files, release, req)
		if !ok {
			lastErr = fmt.Errorf("torbox cache had no matching video file")
			continue
		}
		filename := firstNonEmpty(file.Name, file.ShortName, release.Filename)
		label, quality := releaseLabels(release, "TorBox", file)
		if canDirectPlay(filename, file.MimeType, release) {
			link, err := c.torboxRequestDL(ctx, torrentID, file.ID)
			if err == nil && link != "" {
				return []model.StreamSource{{
					ID:      fmt.Sprintf("debrid-torbox-%s", shortHash(release.InfoHash)),
					Label:   label + " · direct",
					Type:    "mp4",
					URL:     link,
					Quality: quality,
				}}, nil
			}
			if err != nil {
				lastErr = err
			}
		}
		streamURL, err := c.torboxCreateStream(ctx, torrentID, file.ID, c.targetQuality)
		if err != nil {
			lastErr = err
			continue
		}
		if streamURL == "" {
			lastErr = fmt.Errorf("torbox returned empty stream url")
			continue
		}
		return []model.StreamSource{{
			ID:      fmt.Sprintf("debrid-torbox-%s", shortHash(release.InfoHash)),
			Label:   label,
			Type:    "hls",
			URL:     streamURL,
			Quality: quality,
		}}, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, nil
}

func (c *Client) torboxWaitForTorrent(ctx context.Context, torrentID int) (*torboxTorrent, error) {
	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
		torrent, err := c.torboxListTorrent(ctx, torrentID)
		if err != nil {
			lastErr = err
			continue
		}
		if len(torrent.Files) > 0 || torrent.DownloadFinished || torrent.DownloadPresent {
			return torrent, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("torbox torrent %d not ready", torrentID)
}

func shortHash(hash string) string {
	if len(hash) > 8 {
		return hash[:8]
	}
	return hash
}

func pickCachedFile(files []torboxFile, release Release, req playback.ResolveRequest) (torboxFile, bool) {
	bestScore := -1
	var best torboxFile
	for _, file := range files {
		name := firstNonEmpty(file.Name, file.ShortName)
		lower := strings.ToLower(name)
		if !isVideoFile(lower, file.MimeType) {
			continue
		}
		score := 0
		if req.Kind == "tv" && req.Season > 0 && req.Episode > 0 {
			matches := tvPattern.FindAllStringSubmatch(name, -1)
			episodeMatch := false
			for _, match := range matches {
				season, _ := strconv.Atoi(match[1])
				episode, _ := strconv.Atoi(match[2])
				if season == req.Season && episode == req.Episode {
					episodeMatch = true
					break
				}
			}
			if episodeMatch {
				score += 10000
			}
		}
		if resolutionPattern.MatchString(lower) {
			score += 100
		}
		if remuxPattern.MatchString(lower) || blurayPattern.MatchString(lower) {
			score += 50
		}
		// Prefer the largest matching video file (main feature over extras).
		score += int(file.Size / (1 << 28)) // ~256 MiB units; keeps int small enough
		if score > bestScore {
			bestScore = score
			best = file
		}
	}
	if bestScore < 0 {
		return torboxFile{}, false
	}
	return best, true
}

func isVideoFile(lowerName, mimeType string) bool {
	switch filepath.Ext(lowerName) {
	case ".mkv", ".mp4", ".m4v", ".avi", ".ts", ".mov", ".webm", ".wmv", ".mpg", ".mpeg":
		return true
	case "":
		lowerType := strings.ToLower(mimeType)
		return strings.HasPrefix(lowerType, "video/")
	}
	return false
}

func canDirectPlay(filename, mimeType string, release Release) bool {
	if release.HEVC || release.AV1 || release.DV || release.TrueHD || release.DTSHD || release.Remux {
		return false
	}
	ext := strings.ToLower(filepath.Ext(filename))
	if ext == ".mp4" || ext == ".m4v" {
		return true
	}
	if ext == "" && strings.Contains(strings.ToLower(mimeType), "mp4") {
		return true
	}
	return false
}

func releaseLabels(release Release, provider string, file torboxFile) (label string, quality string) {
	sizeGB := release.SizeGB
	if sizeGB == 0 && file.Size > 0 {
		sizeGB = float64(file.Size) / 1e9
	}
	parts := []string{"Debrid", provider}
	quality = "Auto"
	if release.Resolution > 0 {
		parts = append(parts, fmt.Sprintf("%dp", release.Resolution))
		quality = fmt.Sprintf("%dp", release.Resolution)
	}
	if release.Remux {
		parts = append(parts, "Remux")
		quality += " Remux"
	} else if release.Bluray {
		parts = append(parts, "BluRay")
	} else if release.WebDL {
		parts = append(parts, "WEB-DL")
	}
	if release.DV {
		parts = append(parts, "DoVi")
	}
	if release.HDR10Plus {
		parts = append(parts, "HDR10+")
	} else if release.HDR {
		parts = append(parts, "HDR")
	}
	switch {
	case release.HEVC:
		parts = append(parts, "HEVC")
	case release.AV1:
		parts = append(parts, "AV1")
	case release.AVC:
		parts = append(parts, "AVC")
	}
	switch {
	case release.TrueHD || release.Atmos:
		parts = append(parts, "TrueHD/Atmos")
	case release.DTSHD:
		parts = append(parts, "DTS-HD")
	case release.AAC:
		parts = append(parts, "AAC")
	}
	if sizeGB > 0 {
		parts = append(parts, fmt.Sprintf("%.1f GB", sizeGB))
	}
	return strings.Join(parts, " · "), strings.TrimSpace(quality)
}
