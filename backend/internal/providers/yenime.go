package providers

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/playback/backend/internal/model"
	"github.com/playback/backend/internal/playback"
)

const (
	yenimeBase  = "https://proxy.yenime.net"
	flikhubBase = "https://proxy1.flikhub.net"
)

// proxySource mirrors the single-source JSON shape used by the Cinezo proxy
// providers (YeniMe, FlikHub).
type proxySource struct {
	Source    string `json:"source"`
	Label     string `json:"label"`
	Type      string `json:"type"`
	URL       string `json:"url"`
	Quality   string `json:"quality"`
	Qualities []struct {
		Quality string `json:"quality"`
		Codec   string `json:"codec"`
		URL     string `json:"url"`
	} `json:"qualities"`
}

type proxyResponse struct {
	Source    *proxySource  `json:"source"`
	Sources   []proxySource `json:"sources"`
	Subtitles []struct {
		URL      string `json:"url"`
		Language string `json:"language"`
		Label    string `json:"label"`
	} `json:"subtitles"`
}

// Yenime returns HEVC DASH (or HLS on some titles) via proxy.yenime.net.
// Origin is down (522) at the latest probe; the adapter is kept so it starts
// contributing again once the origin recovers.
type Yenime struct {
	client *http.Client
}

func NewYenime() *Yenime { return &Yenime{client: newHTTPClient()} }

func (y *Yenime) Name() string { return "yenime" }

func (y *Yenime) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	endpoint := fmt.Sprintf("%s/movie?id=%d&mode=json&sources=zendaya&hevc=1", yenimeBase, req.ID)
	if req.Kind == "tv" {
		endpoint = fmt.Sprintf("%s/tv?id=%d&season=%d&episode=%d&mode=json&sources=zendaya&hevc=1", yenimeBase, req.ID, req.Season, req.Episode)
	}
	return resolveProxySource(ctx, y.client, "yenime", "Yenime", endpoint, false)
}

// Flikhub proxies Berlin/Sadie HLS sources with 1080p max quality.
type Flikhub struct {
	client *http.Client
}

func NewFlikhub() *Flikhub { return &Flikhub{client: newHTTPClient()} }

func (f *Flikhub) Name() string { return "flikhub" }

func (f *Flikhub) Resolve(ctx context.Context, req playback.ResolveRequest) ([]model.StreamSource, []model.SkipSegment, error) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	endpoint := fmt.Sprintf("%s/movie?id=%d&mode=json&sources=berlin&hevc=1", flikhubBase, req.ID)
	if req.Kind == "tv" {
		endpoint = fmt.Sprintf("%s/tv?id=%d&season=%d&episode=%d&mode=json&sources=berlin&hevc=1", flikhubBase, req.ID, req.Season, req.Episode)
	}
	return resolveProxySource(ctx, f.client, "flikhub", "FlikHub", endpoint, false)
}

func resolveProxySource(ctx context.Context, client *http.Client, idPrefix, displayName, endpoint string, _ bool) ([]model.StreamSource, []model.SkipSegment, error) {
	headers := map[string]string{
		"Origin":  "https://player.cinezo.live",
		"Referer": "https://player.cinezo.live/",
	}
	var payload proxyResponse
	if err := getJSON(ctx, client, endpoint, headers, &payload); err != nil {
		return nil, nil, err
	}

	entries := make([]proxySource, 0, 4)
	if payload.Source != nil && (payload.Source.URL != "" || len(payload.Source.Qualities) > 0) {
		entries = append(entries, *payload.Source)
	}
	entries = append(entries, payload.Sources...)
	if len(entries) == 0 {
		return nil, nil, fmt.Errorf("%w: empty response", playback.ErrNoSources)
	}

	var subs []model.SubtitleTrack
	for i, sub := range payload.Subtitles {
		if sub.URL == "" {
			continue
		}
		label := sub.Label
		if label == "" {
			label = sub.Language
		}
		subs = append(subs, model.SubtitleTrack{
			ID:       fmt.Sprintf("%s-sub-%d", idPrefix, i),
			Label:    label,
			Language: sub.Language,
			URL:      sub.URL,
			Format:   "vtt",
		})
	}

	sources := make([]model.StreamSource, 0, 4)
	for i, entry := range entries {
		if len(entry.Qualities) > 0 {
			for j, quality := range entry.Qualities {
				if quality.URL == "" {
					continue
				}
				url := absoluteURL(proxyBaseFor(endpoint), quality.URL)
				kind := normalizeType(entry.Type, url)
				if kind == "dash" {
					// The current web player only supports HLS and MP4.
					continue
				}
				label := displayName
				if entry.Label != "" {
					label = displayName + " · " + entry.Label
				}
				qualityLabel := strings.TrimSpace(quality.Quality)
				if qualityLabel != "" && quality.Codec != "" {
					qualityLabel += " " + strings.ToUpper(quality.Codec)
				}
				sources = append(sources, model.StreamSource{
					ID:        fmt.Sprintf("%s-%d-%d", idPrefix, i, j),
					Label:     label,
					Type:      kind,
					URL:       url,
					Quality:   qualityLabel,
					Headers:   copyHeaders(headers),
					Subtitles: subs,
				})
			}
			continue
		}
		if entry.URL == "" {
			continue
		}
		url := absoluteURL(proxyBaseFor(endpoint), entry.URL)
		kind := normalizeType(entry.Type, url)
		if kind == "dash" {
			continue
		}
		label := displayName
		if entry.Label != "" {
			label = displayName + " · " + entry.Label
		}
		sources = append(sources, model.StreamSource{
			ID:        fmt.Sprintf("%s-%d", idPrefix, i),
			Label:     label,
			Type:      kind,
			URL:       url,
			Quality:   qualityLabel(entry.Quality),
			Headers:   copyHeaders(headers),
			Subtitles: subs,
		})
	}
	if len(sources) == 0 {
		return nil, nil, fmt.Errorf("%w: only DASH or empty", playback.ErrNoSources)
	}
	return sources, nil, nil
}

func proxyBaseFor(endpoint string) string {
	if strings.Contains(endpoint, flikhubBase) {
		return flikhubBase
	}
	return yenimeBase
}
