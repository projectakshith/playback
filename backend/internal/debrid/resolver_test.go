package debrid

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/playback/backend/internal/playback"
)

func TestTorBoxResolveFlow(t *testing.T) {
	const hash = "e3be973683959813767e5a914a89c4d34dd564eb"
	mux := http.NewServeMux()
	mux.HandleFunc("/stream/movie/tt15239678.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"streams": []map[string]any{{
				"name":        "[TORRENT] Test 2160p",
				"description": "Dune Part Two 2024 2160p UHD Blu-ray Remux DoVi HDR10+ HEVC TrueHD Atmos.mkv\n💾 64.3 GB",
				"infoHash":    hash,
				"behaviorHints": map[string]any{
					"filename":  "Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.HEVC.TrueHD.Atmos.mkv",
					"videoSize": int64(69054203359),
				},
			}},
		})
	})
	mux.HandleFunc("/v1/api/torrents/checkcached", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("hash"); !strings.Contains(got, hash) {
			t.Errorf("checkcached hash query = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true,
			"error":   nil,
			"detail":  "ok",
			"data": []map[string]any{{
				"hash":  hash,
				"name":  "Dune remux",
				"files": []map[string]any{{"name": "Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.HEVC.TrueHD.Atmos.mkv", "size": int64(69054203359)}},
			}},
		})
	})
	mux.HandleFunc("/v1/api/torrents/createtorrent", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
			t.Errorf("createtorrent method/content-type = %s %s", r.Method, r.Header.Get("Content-Type"))
		}
		_ = r.ParseMultipartForm(1 << 20)
		if got := r.FormValue("magnet"); !strings.Contains(got, hash) {
			t.Errorf("magnet = %q", got)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true, "error": nil, "detail": "created",
			"data": map[string]any{"torrent_id": 123, "hash": hash},
		})
	})
	mux.HandleFunc("/v1/api/torrents/mylist", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true, "error": nil, "detail": "ok",
			"data": map[string]any{
				"id": 123, "hash": hash, "download_finished": true, "download_present": true,
				"files": []map[string]any{{"id": 55, "name": "Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.HEVC.TrueHD.Atmos.mkv", "size": int64(69054203359)}},
			},
		})
	})
	mux.HandleFunc("/v1/api/stream/createstream", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer dummy" {
			t.Errorf("missing bearer auth on createstream")
		}
		if r.URL.Query().Get("chosen_resolution_index") != "7" {
			t.Errorf("resolution index = %q", r.URL.Query().Get("chosen_resolution_index"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"success": true, "error": nil, "detail": "ok",
			"data": map[string]any{"hls_url": "https://cdn.example/master.m3u8"},
		})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := New(Config{
		TorBoxAPIKey:  "dummy",
		TargetQuality: 2160,
		PreferRemux:   true,
		Indexers:      []Indexer{{Name: "Test", Prefix: srv.URL + "/stream/"}},
		IMDbLookup: func(ctx context.Context, kind string, tmdbID int) (string, error) {
			return "tt15239678", nil
		},
	})
	client.torboxBase = srv.URL + "/v1/api"

	sources, _, err := client.Resolve(context.Background(), playback.ResolveRequest{Kind: "movie", ID: 693134, Title: "Dune: Part Two", Year: 2024})
	if err != nil {
		t.Fatalf("resolve failed: %v", err)
	}
	if len(sources) != 1 || sources[0].Type != "hls" || sources[0].URL != "https://cdn.example/master.m3u8" {
		t.Fatalf("unexpected sources: %+v", sources)
	}
	if !strings.Contains(sources[0].Label, "TorBox") || !strings.Contains(sources[0].Label, "Remux") {
		t.Fatalf("unexpected label: %q", sources[0].Label)
	}
}
