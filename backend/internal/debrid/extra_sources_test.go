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

func TestParseYTSResponseKeepsHighResolutionRelease(t *testing.T) {
	body := []byte(`{
	  "status":"ok",
	  "data":{"movies":[
	    {"imdb_code":"tt15239678","title_long":"Dune: Part Two (2024)","year":2024,"torrents":[
	      {"hash":"e90fc3200abc11b633c6a15c881011d3a17675a6","quality":"2160p","type":"web","video_codec":"x265","bit_depth":"10","seeds":100,"size_bytes":7945689498},
	      {"hash":"d917bf1d459399ee01b31a9d98a73745a878e4d7","quality":"1080p","type":"web","video_codec":"x265","bit_depth":"10","seeds":100,"size_bytes":2995739689}
	    ]},
	    {"imdb_code":"tt99999999","title_long":"Another Movie (2024)","torrents":[
	      {"hash":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","quality":"2160p","type":"web","video_codec":"x265","seeds":10,"size_bytes":1000}
	    ]}
	  ]}
	}`)
	req := playback.ResolveRequest{Kind: "movie", ID: 693134, Title: "Dune: Part Two", Year: 2024}
	releases, err := parseYTSResponse(body, "tt15239678", req, 2160, true)
	if err != nil {
		t.Fatalf("parseYTSResponse: %v", err)
	}
	if len(releases) != 2 {
		t.Fatalf("got %d releases, want 2: %+v", len(releases), releases)
	}
	var found bool
	for _, r := range releases {
		if r.InfoHash != "e90fc3200abc11b633c6a15c881011d3a17675a6" {
			continue
		}
		found = true
		if r.Indexer != "YTS" || r.Resolution != 2160 || !r.HEVC || !r.WebDL || r.Seeders != 100 || r.SizeGB < 7.9 || r.SizeGB > 8.0 {
			t.Fatalf("unexpected YTS release: %+v", r)
		}
	}
	if !found {
		t.Fatalf("expected 2160p YTS release, got %+v", releases)
	}
}

func TestParseKnabenResponseFiltersTitleAndEpisode(t *testing.T) {
	body := []byte(`{"hits":[
	  {"title":"Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.TrueHD.7.1.Atmos-FraMeSToR","hash":"EEE7F700C17BB89A63D0991EBB5F0B20DE1B1D69","bytes":64290000000,"seeders":738,"tracker":"The Pirate Bay","magnetUrl":"magnet:?xt=urn:btih:EEE7F700C17BB89A63D0991EBB5F0B20DE1B1D69&tr=udp%3A%2F%2Ftracker.opentrackr.org%3A1337%2Fannounce"},
	  {"title":"Dune Part Two (2024) [1080p] [WEBRip] 88","hash":"2770FE270845674966E184BE60ED1BE0FE494F3A","bytes":2968337547,"seeders":3017,"tracker":"The Pirate Bay"},
	  {"title":"The Bad Guys Breaking In S01E01 1080p","hash":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","bytes":100,"seeders":2}
	]}`)
	req := playback.ResolveRequest{Kind: "movie", ID: 693134, Title: "Dune: Part Two", Year: 2024}
	releases, err := parseKnabenResponse(body, req, 2160, true)
	if err != nil {
		t.Fatalf("parseKnabenResponse: %v", err)
	}
	if len(releases) != 2 {
		t.Fatalf("got %d releases, want 2: %+v", len(releases), releases)
	}
	first := releases[0]
	if first.Resolution != 2160 || !first.Remux || !first.DV || !first.HEVC || !first.TrueHD || first.Seeders != 738 {
		t.Fatalf("unexpected Knaben release: %+v", first)
	}
	if first.InfoHash != "eee7f700c17bb89a63d0991ebb5f0b20de1b1d69" {
		t.Fatalf("hash was not normalized lower-case: %q", first.InfoHash)
	}
	if len(first.Trackers) == 0 {
		t.Fatalf("expected tracker list extracted from magnet: %+v", first)
	}

	tvReq := playback.ResolveRequest{Kind: "tv", ID: 1396, Season: 1, Episode: 1, Title: "Breaking Bad"}
	tvBody := []byte(`{"hits":[
	  {"title":"Breaking.Bad.S01E01.Pilot.2160p.WEB-DL","hash":"cccccccccccccccccccccccccccccccccccccccc","bytes":1000,"seeders":50},
	  {"title":"Breaking.Bad.S01E02.2160p.WEB-DL","hash":"dddddddddddddddddddddddddddddddddddddddd","bytes":1000,"seeders":40}
	]}`)
	tv, err := parseKnabenResponse(tvBody, tvReq, 2160, true)
	if err != nil {
		t.Fatalf("parseKnabenResponse tv: %v", err)
	}
	if len(tv) != 1 || tv[0].InfoHash != "cccccccccccccccccccccccccccccccccccccccc" {
		t.Fatalf("expected only S01E01 release, got %+v", tv)
	}
}

func TestKnabenQuery(t *testing.T) {
	if got := knabenQuery(playback.ResolveRequest{Kind: "movie", Title: "Dune: Part Two", Year: 2024}); got != "Dune Part Two 2024" {
		t.Fatalf("movie query = %q", got)
	}
	if got := knabenQuery(playback.ResolveRequest{Kind: "tv", Title: "The Office", Season: 2, Episode: 3}); got != "The Office S02E03" {
		t.Fatalf("tv query = %q", got)
	}
	if got := knabenQuery(playback.ResolveRequest{Kind: "movie", Title: "  "}); got != "" {
		t.Fatalf("blank title should yield empty query, got %q", got)
	}
}

func TestSearchYTSAndKnabenHTTP(t *testing.T) {
	ytsStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("query_term") != "tt15239678" {
			t.Errorf("unexpected YTS query_term %q", r.URL.Query().Get("query_term"))
		}
		_, _ = w.Write([]byte(`{"status":"ok","data":{"movies":[{"imdb_code":"tt15239678","title_long":"Dune: Part Two (2024)","torrents":[{"hash":"e90fc3200abc11b633c6a15c881011d3a17675a6","quality":"2160p","type":"web","video_codec":"x265","seeds":100,"size_bytes":7945689498}]}]}}`))
	}))
	defer ytsStub.Close()
	knabenStub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("Knaben method = %s, want POST", r.Method)
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("Knaben body decode: %v", err)
		}
		if req["query"] != "Dune Part Two 2024" || req["search_field"] != "title" {
			t.Errorf("unexpected Knaben request body: %+v", req)
		}
		_, _ = w.Write([]byte(`{"hits":[{"title":"Dune Part Two (2024) [2160p] [WEBRip]","hash":"2770fe270845674966e184be60ed1be0fe494f3a","bytes":2968337547,"seeders":3017}]}`))
	}))
	defer knabenStub.Close()

	oldYTS, oldKnaben := ytsAPIURL, knabenAPIURL
	ytsAPIURL, knabenAPIURL = ytsStub.URL, knabenStub.URL
	defer func() { ytsAPIURL, knabenAPIURL = oldYTS, oldKnaben }()

	req := playback.ResolveRequest{Kind: "movie", ID: 693134, Title: "Dune: Part Two", Year: 2024}
	httpClient := &http.Client{}
	yts, err := searchYTS(context.Background(), httpClient, "tt15239678", req, 2160, true)
	if err != nil || len(yts) != 1 || yts[0].Indexer != "YTS" {
		t.Fatalf("searchYTS = %+v, err=%v", yts, err)
	}
	knaben, err := searchKnaben(context.Background(), httpClient, req, 2160, true)
	if err != nil || len(knaben) != 1 || knaben[0].Indexer != "Knaben" {
		t.Fatalf("searchKnaben = %+v, err=%v", knaben, err)
	}
	if !strings.Contains(knaben[0].Filename, "Dune Part Two") {
		t.Fatalf("unexpected Knaben filename %q", knaben[0].Filename)
	}
}
