package debrid

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"unicode"

	"github.com/playback/backend/internal/playback"
)

var (
	ytsAPIURL    = "https://movies-api.accel.li/api/v2/list_movies.json"
	knabenAPIURL = "https://api.knaben.org/v1"
)

type ytsResponse struct {
	Status string `json:"status"`
	Data   struct {
		Movies []struct {
			IMDbCode  string `json:"imdb_code"`
			TitleLong string `json:"title_long"`
			Title     string `json:"title"`
			Year      int    `json:"year"`
			Torrents  []struct {
				Hash       string `json:"hash"`
				Quality    string `json:"quality"`
				Type       string `json:"type"`
				VideoCodec string `json:"video_codec"`
				BitDepth   string `json:"bit_depth"`
				Seeds      int    `json:"seeds"`
				Peers      int    `json:"peers"`
				SizeBytes  int64  `json:"size_bytes"`
			} `json:"torrents"`
		} `json:"movies"`
	} `json:"data"`
}

// searchYTS queries the keyless YTS movie API, which exposes 1080p and 2160p
// WEB/BluRay x264/x265 releases by IMDb id.
func searchYTS(ctx context.Context, httpClient *http.Client, imdb string, req playback.ResolveRequest, targetQuality int, preferRemux bool) ([]Release, error) {
	if req.Kind != "movie" || !strings.HasPrefix(imdb, "tt") {
		return nil, nil
	}
	query := url.Values{"query_term": {imdb}, "limit": {"20"}}
	body, err := fetchJSONBody(ctx, httpClient, ytsAPIURL+"?"+query.Encode())
	if err != nil {
		return nil, err
	}
	return parseYTSResponse(body, imdb, req, targetQuality, preferRemux)
}

func parseYTSResponse(body []byte, imdb string, req playback.ResolveRequest, targetQuality int, preferRemux bool) ([]Release, error) {
	var payload ytsResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("YTS decode: %w", err)
	}
	releases := make([]Release, 0, 8)
	seen := make(map[string]bool)
	for _, movie := range payload.Data.Movies {
		if movie.IMDbCode != "" && imdb != "" && !strings.EqualFold(movie.IMDbCode, imdb) {
			continue
		}
		title := strings.TrimSpace(movie.TitleLong)
		if title == "" {
			title = strings.TrimSpace(movie.Title)
			if movie.Year > 0 {
				title = fmt.Sprintf("%s (%d)", title, movie.Year)
			}
		}
		for _, torrent := range movie.Torrents {
			hash := strings.ToLower(strings.TrimSpace(torrent.Hash))
			if !hashPattern.MatchString(hash) || seen[hash] {
				continue
			}
			typeLabel := ytsTypeLabel(torrent.Type)
			codec := strings.TrimSpace(torrent.VideoCodec)
			if torrent.BitDepth != "" && torrent.BitDepth != "8" {
				codec += " 10bit"
			}
			quality := strings.TrimSpace(torrent.Quality)
			filename := strings.TrimSpace(fmt.Sprintf("%s %s %s %s.mkv", title, quality, typeLabel, codec))
			stream := indexerStream{
				Name:     "YTS",
				Title:    fmt.Sprintf("%s\n👤 %d", filename, torrent.Seeds),
				InfoHash: hash,
			}
			stream.BehaviorHints.Filename = filename
			stream.BehaviorHints.VideoSize = torrent.SizeBytes
			release, ok := parseRelease(stream, "YTS", req)
			if !ok {
				continue
			}
			seen[hash] = true
			scoreRelease(&release, targetQuality, preferRemux)
			releases = append(releases, release)
		}
	}
	return releases, nil
}

func ytsTypeLabel(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "web":
		return "WEB-DL"
	case "bluray":
		return "BluRay"
	default:
		return strings.TrimSpace(raw)
	}
}

type knabenResponse struct {
	Hits []struct {
		Title     string `json:"title"`
		Hash      string `json:"hash"`
		MagnetURL string `json:"magnetUrl"`
		Tracker   string `json:"tracker"`
		Category  string `json:"category"`
		Bytes     int64  `json:"bytes"`
		Seeders   int    `json:"seeders"`
		Peers     int    `json:"peers"`
	} `json:"hits"`
}

// searchKnaben queries Knaben's multi-tracker search API by title (the API
// has no IMDb lookup). YTS/Knaben are queried alongside the addon indexers.
func searchKnaben(ctx context.Context, httpClient *http.Client, req playback.ResolveRequest, targetQuality int, preferRemux bool) ([]Release, error) {
	if req.Kind != "movie" && req.Kind != "tv" {
		return nil, nil
	}
	query := knabenQuery(req)
	if query == "" {
		return nil, nil
	}
	requestBody := map[string]any{
		"search_type":     "100%",
		"search_field":    "title",
		"query":           query,
		"categories":      []int{2000000},
		"order_by":        "seeders",
		"order_direction": "desc",
		"from":            0,
		"size":            50,
		"hide_unsafe":     true,
		"hide_xxx":        true,
	}
	body, err := json.Marshal(requestBody)
	if err != nil {
		return nil, err
	}
	raw, err := postJSONBody(ctx, httpClient, knabenAPIURL, body)
	if err != nil {
		return nil, err
	}
	return parseKnabenResponse(raw, req, targetQuality, preferRemux)
}

func parseKnabenResponse(body []byte, req playback.ResolveRequest, targetQuality int, preferRemux bool) ([]Release, error) {
	var payload knabenResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("Knaben decode: %w", err)
	}
	releases := make([]Release, 0, 16)
	seen := make(map[string]bool)
	for _, hit := range payload.Hits {
		hash := strings.ToLower(strings.TrimSpace(hit.Hash))
		if !hashPattern.MatchString(hash) || seen[hash] || strings.TrimSpace(hit.Title) == "" {
			continue
		}
		if !titleMatchesQuery(req.Title, hit.Title) {
			continue
		}
		stream := indexerStream{
			Name:     "Knaben",
			Title:    fmt.Sprintf("%s\n👤 %d", hit.Title, hit.Seeders),
			InfoHash: hash,
			Sources:  magnetTrackers(hit.MagnetURL),
		}
		stream.BehaviorHints.Filename = hit.Title
		stream.BehaviorHints.VideoSize = hit.Bytes
		release, ok := parseRelease(stream, "Knaben", req)
		if !ok {
			continue
		}
		seen[hash] = true
		scoreRelease(&release, targetQuality, preferRemux)
		releases = append(releases, release)
	}
	return releases, nil
}

func knabenQuery(req playback.ResolveRequest) string {
	title := cleanQueryTitle(req.Title)
	if title == "" {
		return ""
	}
	if req.Kind == "tv" && req.Season > 0 && req.Episode > 0 {
		return fmt.Sprintf("%s S%02dE%02d", title, req.Season, req.Episode)
	}
	if req.Year > 0 {
		return fmt.Sprintf("%s %d", title, req.Year)
	}
	return title
}

func cleanQueryTitle(title string) string {
	fields := strings.FieldsFunc(strings.TrimSpace(title), func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r))
	})
	return strings.Join(fields, " ")
}

func compactTitle(value string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(value) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func titleMatchesQuery(title, hitTitle string) bool {
	needle := compactTitle(title)
	if needle == "" {
		return true
	}
	return strings.Contains(compactTitle(hitTitle), needle)
}

func magnetTrackers(magnet string) []string {
	parsed, err := url.Parse(strings.TrimSpace(magnet))
	if err != nil || parsed.Scheme == "" {
		return nil
	}
	values := parsed.Query()["tr"]
	out := make([]string, 0, len(values))
	for _, tracker := range values {
		tracker = strings.TrimSpace(tracker)
		if tracker != "" {
			out = append(out, "tracker:"+tracker)
		}
	}
	return out
}

func postJSONBody(ctx context.Context, httpClient *http.Client, endpoint string, body []byte) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, req.URL.Host)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, err
	}
	return raw, nil
}
