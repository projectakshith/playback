package providers

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const cynevaBase = "https://api.cyneva.space"

// Cyneva is an aggregator API that resolves multiple upstream providers
// (VidRock, VidPrime, Hexa, CineJoy, KKPhim, FlixHQ 4K, ...) into proxied HLS
// manifests. It exposes working 2160p sources on some titles.
type Cyneva struct {
	client *http.Client
}

func NewCyneva() *Cyneva { return &Cyneva{client: newHTTPClient()} }

func (c *Cyneva) Name() string { return "cyneva" }

func (c *Cyneva) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	endpoint := fmt.Sprintf("%s/api/v1/streams/movie/%d", cynevaBase, req.ID)
	if req.Kind == "tv" {
		endpoint = fmt.Sprintf("%s/api/v1/streams/tv/%d?season=%d&episode=%d", cynevaBase, req.ID, req.Season, req.Episode)
	}

	var payload struct {
		Sources []struct {
			ID            string `json:"id"`
			ProviderID    string `json:"providerId"`
			ProviderLabel string `json:"providerLabel"`
			ServerName    string `json:"serverName"`
			URL           string `json:"url"`
			Kind          string `json:"kind"`
			Quality       string `json:"quality"`
			Resolution    int    `json:"resolution"`
			Codec         string `json:"codec"`
		} `json:"sources"`
	}
	headers := map[string]string{
		"Origin":  "https://cyneva.space",
		"Referer": "https://cyneva.space/",
	}
	if err := getJSON(ctx, c.client, endpoint, headers, &payload); err != nil {
		return nil, nil, err
	}
	if len(payload.Sources) == 0 {
		return nil, nil, fmt.Errorf("%w: empty response", playback.ErrNoSources)
	}

	mediaHeaders := map[string]string{
		"Origin":  "https://cyneva.space",
		"Referer": "https://cyneva.space/",
	}
	sources := make([]model.StreamSource, 0, len(payload.Sources))
	for i, src := range payload.Sources {
		if src.URL == "" {
			continue
		}
		abs := absoluteURL(cynevaBase, src.URL)
		kind := normalizeType(src.Kind, abs)

		labelParts := []string{"Cyneva", src.ProviderLabel, src.ServerName}
		label := joinNonEmpty(" · ", labelParts...)
		if label == "Cyneva" {
			label = "Cyneva · source " + strconv.Itoa(i+1)
		}

		quality := src.Quality
		if quality == "" && src.Resolution > 0 {
			quality = strconv.Itoa(src.Resolution) + "p"
		}

		id := "cyneva-" + sanitizeID(src.ID)
		if id == "cyneva-" {
			id = fmt.Sprintf("cyneva-%d", i)
		}
		source := model.StreamSource{
			ID:      id,
			Label:   label,
			Type:    kind,
			URL:     abs,
			Quality: qualityLabel(quality),
			Headers: copyHeaders(mediaHeaders),
		}
		sources = append(sources, source)
	}
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: no usable sources", playback.ErrNoSources)
	}
	return sources, nil, nil
}

func sanitizeID(value string) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		case r == ':', r == '.', r == ' ':
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func joinNonEmpty(sep string, parts ...string) string {
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return strings.Join(out, sep)
}

// ensure url.Values is used (keeps helper available for query-heavy adapters).
var _ = url.Values{}
