package debrid

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/playback/backend/internal/playback"
)

// Indexer is a Stremio-compatible stream addon JSON endpoint.
type Indexer struct {
	Name   string
	Prefix string // URL prefix ending in /stream/
}

var defaultIndexers = []Indexer{
	{Name: "Torrentio", Prefix: "https://torrentio.strem.fun/stream/"},
	{Name: "Comet", Prefix: "https://comet.feels.legal/stream/"},
	// StremThru Torz is a Stremio addon fronting multiple public torrent
	// indexers (P2P stores only). The path segment is the URL-safe base64
	// config {"indexers":null,"stores":[{"c":"p2p","t":""}]}.
	{Name: "StremThru", Prefix: "https://stremthru.13377001.xyz/stremio/torz/eyJpbmRleGVycyI6bnVsbCwic3RvcmVzIjpbeyJjIjoicDJwIiwidCI6IiJ9XX0=/stream/"},
}

type indexerStream struct {
	Name          string   `json:"name"`
	Title         string   `json:"title"`
	Description   string   `json:"description"`
	InfoHash      string   `json:"infoHash"`
	FileIdx       int      `json:"fileIdx"`
	Sources       []string `json:"sources"`
	BehaviorHints struct {
		Filename  string `json:"filename"`
		VideoSize int64  `json:"videoSize"`
	} `json:"behaviorHints"`
}

type indexerPayload struct {
	Streams []indexerStream `json:"streams"`
}

// Release is one parsed torrent candidate from a stream indexer.
type Release struct {
	InfoHash   string   `json:"infoHash"`
	FileIdx    int      `json:"fileIdx"`
	Filename   string   `json:"filename"`
	Trackers   []string `json:"trackers,omitempty"`
	Raw        string   `json:"-"`
	Indexer    string   `json:"indexer"`
	Resolution int      `json:"resolution"`
	SizeGB     float64  `json:"sizeGb,omitempty"`
	Seeders    int      `json:"seeders,omitempty"`
	Remux      bool     `json:"remux"`
	Bluray     bool     `json:"bluray"`
	WebDL      bool     `json:"webdl"`
	HDR        bool     `json:"hdr"`
	HDR10Plus  bool     `json:"hdr10Plus"`
	DV         bool     `json:"dv"`
	HEVC       bool     `json:"hevc"`
	AVC        bool     `json:"avc"`
	AV1        bool     `json:"av1"`
	TrueHD     bool     `json:"truehd"`
	Atmos      bool     `json:"atmos"`
	DTSHD      bool     `json:"dtshd"`
	AAC        bool     `json:"aac"`
	Score      int      `json:"score"`
}

// SearchReleases fetches and ranks torrent releases from Stremio-style stream
// addons without requiring a debrid account.
func SearchReleases(ctx context.Context, httpClient *http.Client, imdb string, req playback.ResolveRequest, targetQuality int, preferRemux bool, indexers []Indexer) ([]Release, error) {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 20 * time.Second}
	}
	c := &Client{
		http:          httpClient,
		indexers:      indexers,
		targetQuality: targetQuality,
		preferRemux:   preferRemux,
	}
	return c.searchIndexers(ctx, imdb, req)
}

var (
	hashPattern       = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)
	tvPattern         = regexp.MustCompile(`(?i)s(\d{1,2})[ ._-]?e(\d{1,3})`)
	resolutionPattern = regexp.MustCompile(`(?i)\b(4320|2160|1440|1080|720|576|480|360)p\b`)
	resolutionDim     = regexp.MustCompile(`(?i)\b(3840x2160|1920x1080|1280x720|854x480)\b`)
	sizePattern       = regexp.MustCompile(`(?i)(\d+(?:\.\d+)?)\s*(?:gb|gib)\b`)
	skipPattern       = regexp.MustCompile(`(?i)\b(trailer|sample|teaser|featurette)\b`)
	filenamePattern   = regexp.MustCompile(`(?i)([^\r\n]+?\.(?:mkv|mp4|m4v|avi|ts|mov))\b`)
	remuxPattern      = regexp.MustCompile(`(?i)\bremux\b`)
	blurayPattern     = regexp.MustCompile(`(?i)\b(bluray|blu-ray|bdrip|bdremux|uhd[ ._-]?bluray)\b`)
	webdlPattern      = regexp.MustCompile(`(?i)\b(web[ ._-]?dl|webrip)\b`)
	hdr10PlusPattern  = regexp.MustCompile(`(?i)\b(hdr10\+|hdr10plus)\b`)
	hdrPattern        = regexp.MustCompile(`(?i)\b(hdr10|hdr)\b`)
	dvPattern         = regexp.MustCompile(`(?i)\b(dv|dovi|dolby[ ._-]?vision)\b`)
	hevcPattern       = regexp.MustCompile(`(?i)\b(hevc|h[ ._-]?265|x265)\b`)
	avcPattern        = regexp.MustCompile(`(?i)\b(avc|h[ ._-]?264|x264)\b`)
	av1Pattern        = regexp.MustCompile(`(?i)\b(av1|av01)\b`)
	truehdPattern     = regexp.MustCompile(`(?i)\b(truehd)\b`)
	atmosPattern      = regexp.MustCompile(`(?i)\batmos\b`)
	dtshdPattern      = regexp.MustCompile(`(?i)\b(dts[ ._-]?hd|dts[ ._-]?x|dtshd|dts)\b`)
	aacPattern        = regexp.MustCompile(`(?i)\b(aac|ddp|e[ ._-]?ac[ ._-]?3|ac3)\b`)
	uhdPattern        = regexp.MustCompile(`(?i)\b(4k|uhd)\b`)
	seedersPattern    = regexp.MustCompile(`👤\s*(\d+)`)
)

func parseRelease(stream indexerStream, indexerName string, req playback.ResolveRequest) (Release, bool) {
	hash := strings.TrimSpace(stream.InfoHash)
	if !hashPattern.MatchString(hash) {
		return Release{}, false
	}
	filename := strings.TrimSpace(stream.BehaviorHints.Filename)
	if filename == "" {
		source := stream.Title + "\n" + stream.Description
		if match := filenamePattern.FindStringSubmatch(source); len(match) > 1 {
			filename = strings.TrimSpace(match[1])
		}
	}
	raw := strings.Join([]string{stream.Name, stream.Title, stream.Description, filename}, "\n")
	lower := strings.ToLower(raw)
	if skipPattern.MatchString(lower) {
		return Release{}, false
	}

	if req.Kind == "tv" && req.Season > 0 && req.Episode > 0 {
		matches := tvPattern.FindAllStringSubmatch(filename+"\n"+stream.Title, -1)
		if len(matches) > 0 {
			matched := false
			for _, match := range matches {
				season, errS := strconv.Atoi(match[1])
				episode, errE := strconv.Atoi(match[2])
				if errS == nil && errE == nil && season == req.Season && episode == req.Episode {
					matched = true
					break
				}
			}
			if !matched {
				return Release{}, false
			}
		}
	}

	release := Release{
		InfoHash: hash,
		FileIdx:  stream.FileIdx,
		Filename: filename,
		Raw:      strings.TrimSpace(raw),
		Indexer:  indexerName,
	}
	seenTrackers := make(map[string]bool)
	for _, source := range stream.Sources {
		tracker := strings.TrimSpace(source)
		if !strings.HasPrefix(strings.ToLower(tracker), "tracker:") {
			continue
		}
		tracker = strings.TrimSpace(tracker[len("tracker:"):])
		parsed, err := url.Parse(tracker)
		if err != nil || parsed.Host == "" || len(tracker) > 2048 {
			continue
		}
		switch strings.ToLower(parsed.Scheme) {
		case "udp", "http", "https", "ws", "wss":
		default:
			continue
		}
		if seenTrackers[tracker] {
			continue
		}
		seenTrackers[tracker] = true
		release.Trackers = append(release.Trackers, tracker)
		if len(release.Trackers) >= 20 {
			break
		}
	}
	if release.Filename == "" {
		release.Filename = strings.TrimSpace(stream.Title)
	}

	// Prefer the actual file/title/description resolution over the addon's
	// display name (Comet labels every UHD result "2160p" even when the
	// release filename is [1440p], which used to outrank Torrentio metadata
	// and attribute a duplicate hash to Comet).
	release.Resolution = parseReleaseResolution(filename, stream.Title, stream.Description, stream.Name)

	release.Remux = remuxPattern.MatchString(lower)
	release.Bluray = blurayPattern.MatchString(lower)
	release.WebDL = webdlPattern.MatchString(lower)
	release.HDR10Plus = hdr10PlusPattern.MatchString(lower)
	release.HDR = hdrPattern.MatchString(lower)
	release.DV = dvPattern.MatchString(lower)
	release.HEVC = hevcPattern.MatchString(lower)
	release.AVC = avcPattern.MatchString(lower)
	release.AV1 = av1Pattern.MatchString(lower)
	release.TrueHD = truehdPattern.MatchString(lower)
	release.Atmos = atmosPattern.MatchString(lower)
	release.DTSHD = dtshdPattern.MatchString(lower)
	release.AAC = aacPattern.MatchString(lower)

	if match := sizePattern.FindStringSubmatch(lower); len(match) > 1 {
		release.SizeGB, _ = strconv.ParseFloat(match[1], 64)
	}
	if release.SizeGB == 0 && stream.BehaviorHints.VideoSize > 0 {
		release.SizeGB = float64(stream.BehaviorHints.VideoSize) / 1e9
	}
	if match := seedersPattern.FindStringSubmatch(raw); len(match) > 1 {
		release.Seeders, _ = strconv.Atoi(match[1])
	}
	return release, true
}

func parseReleaseResolution(texts ...string) int {
	for _, raw := range texts {
		text := strings.ToLower(raw)
		if text == "" {
			continue
		}
		if match := resolutionPattern.FindStringSubmatch(text); len(match) > 1 {
			if value, err := strconv.Atoi(match[1]); err == nil && value > 0 {
				return value
			}
		}
		if match := resolutionDim.FindStringSubmatch(text); len(match) > 1 {
			switch match[1] {
			case "3840x2160":
				return 2160
			case "1920x1080":
				return 1080
			case "1280x720":
				return 720
			case "854x480":
				return 480
			}
		}
		if uhdPattern.MatchString(text) {
			return 2160
		}
	}
	return 0
}

func scoreRelease(release *Release, targetQuality int, preferRemux bool) {
	score := 0
	res := release.Resolution
	if res > 0 {
		if res > targetQuality {
			score += targetQuality/2 - (res-targetQuality)/10
		} else {
			score += res + 10000
		}
	}
	if release.Remux {
		if preferRemux {
			score += 5000
		} else {
			score += 500
		}
	}
	if release.Bluray {
		score += 800
	}
	if release.WebDL {
		score -= 100
	}
	switch {
	case release.DV:
		score += 350
	case release.HDR10Plus:
		score += 300
	case release.HDR:
		score += 180
	}
	switch {
	case release.Atmos || release.TrueHD:
		score += 250
	case release.DTSHD:
		score += 150
	}
	if release.AVC {
		score += 120
	}
	if release.AAC {
		score += 60
	}
	// Availability matters for streaming: favor releases with more seeders.
	if release.Seeders > 0 {
		score += min(release.Seeders, 1000)
	}
	release.Score = score
}

func (c *Client) searchIndexers(ctx context.Context, imdb string, req playback.ResolveRequest) ([]Release, error) {
	path := "movie/" + imdb
	if req.Kind == "tv" {
		path = fmt.Sprintf("series/%s:%d:%d", imdb, req.Season, req.Episode)
	}

	indexers := c.indexers
	if len(indexers) == 0 {
		indexers = defaultIndexers
	}
	target := c.targetQuality
	if target <= 0 {
		target = 2160
	}
	preferRemux := c.preferRemux

	type result struct {
		releases []Release
		err      error
	}
	// Stremio-style addons plus direct indexer APIs (TPB for movies, EZTV for
	// TV episodes, YTS for 4K/1080p movies and Knaben's multi-tracker search)
	// all fan out in parallel.
	total := len(indexers) + 4
	results := make([]result, total)
	var wg sync.WaitGroup
	for i, indexer := range indexers {
		wg.Add(1)
		go func(index int, source Indexer) {
			defer wg.Done()
			streams, err := c.fetchIndexer(ctx, source, path)
			if err != nil {
				results[index] = result{err: err}
				return
			}
			parsed := make([]Release, 0, len(streams))
			for _, stream := range streams {
				release, ok := parseRelease(stream, source.Name, req)
				if !ok {
					continue
				}
				scoreRelease(&release, target, preferRemux)
				parsed = append(parsed, release)
			}
			results[index] = result{releases: parsed}
		}(i, indexer)
	}
	wg.Add(4)
	go func() {
		defer wg.Done()
		releases, err := searchThePirateBay(ctx, c.http, imdb, req, target, preferRemux)
		results[len(indexers)] = result{releases: releases, err: err}
	}()
	go func() {
		defer wg.Done()
		releases, err := searchEZTV(ctx, c.http, imdb, req, target, preferRemux)
		results[len(indexers)+1] = result{releases: releases, err: err}
	}()
	go func() {
		defer wg.Done()
		releases, err := searchYTS(ctx, c.http, imdb, req, target, preferRemux)
		results[len(indexers)+2] = result{releases: releases, err: err}
	}()
	go func() {
		defer wg.Done()
		releases, err := searchKnaben(ctx, c.http, req, target, preferRemux)
		results[len(indexers)+3] = result{releases: releases, err: err}
	}()
	wg.Wait()

	best := make(map[string]Release)
	var firstErr error
	for _, res := range results {
		if res.err != nil {
			if firstErr == nil {
				firstErr = res.err
			}
			continue
		}
		for _, release := range res.releases {
			if existing, exists := best[release.InfoHash]; exists && existing.Score >= release.Score {
				continue
			}
			best[release.InfoHash] = release
		}
	}

	if len(best) == 0 {
		if firstErr != nil {
			return nil, firstErr
		}
		return nil, nil
	}

	releases := make([]Release, 0, len(best))
	for _, release := range best {
		releases = append(releases, release)
	}
	sort.SliceStable(releases, func(i, j int) bool {
		if releases[i].Score != releases[j].Score {
			return releases[i].Score > releases[j].Score
		}
		return releases[i].SizeGB > releases[j].SizeGB
	})
	return releases, nil
}

func (c *Client) fetchIndexer(ctx context.Context, indexer Indexer, path string) ([]indexerStream, error) {
	rawURL := strings.TrimRight(indexer.Prefix, "/") + "/" + path + ".json"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s returned HTTP %d", indexer.Name, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	var payload indexerPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("%s decode: %w", indexer.Name, err)
	}
	return payload.Streams, nil
}
