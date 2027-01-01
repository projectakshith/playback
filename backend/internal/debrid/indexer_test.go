package debrid

import (
	"fmt"
	"testing"

	"github.com/playback/backend/internal/playback"
)

func TestParseReleaseAndScore(t *testing.T) {
	movie := playback.ResolveRequest{Kind: "movie", ID: 1179380}
	remux := indexerStream{
		Name:        "[TORRENT] Comet 2160p",
		Description: "📄 Dune Part Two 2024 Hybrid 2160p UHD Blu-ray Remux DoVi HDR10+ HEVC TrueHD 7.1 Atmos.mkv\n📹 hevc • DV • HDR10+ • 10bit | 🔊 Atmos • TrueHD • 7.1\n⭐ BluRay REMUX\n💾 64.3 GB",
		InfoHash:    "e3be973683959813767e5a914a89c4d34dd564eb",
		BehaviorHints: struct {
			Filename  string `json:"filename"`
			VideoSize int64  `json:"videoSize"`
		}{Filename: "Dune Part Two 2024 Hybrid 2160p UHD Blu-ray Remux DoVi HDR10+ HEVC TrueHD 7.1 Atmos.mkv", VideoSize: 69054203359},
	}
	parsed, ok := parseRelease(remux, "Comet", movie)
	if !ok {
		t.Fatal("expected remux stream to parse")
	}
	if parsed.Resolution != 2160 || !parsed.Remux || !parsed.DV || !parsed.TrueHD || !parsed.HEVC {
		t.Fatalf("unexpected flags: %+v", parsed)
	}
	if parsed.SizeGB < 60 || parsed.SizeGB > 70 {
		t.Fatalf("size parse failed: %v", parsed.SizeGB)
	}
	scoreRelease(&parsed, 2160, true)

	web := indexerStream{
		Name:     "Torrentio 1080p",
		Title:    "Dune Part Two 2024 1080p WEB-DL H264 AAC",
		InfoHash: "00ea04ed2103da30ca83db62dbe5a3f5e6e5281c",
		BehaviorHints: struct {
			Filename  string `json:"filename"`
			VideoSize int64  `json:"videoSize"`
		}{Filename: "Dune.Part.Two.2024.1080p.WEB-DL.H264.AAC.mp4"},
	}
	parsedWeb, ok := parseRelease(web, "Torrentio", movie)
	if !ok {
		t.Fatal("expected web stream to parse")
	}
	scoreRelease(&parsedWeb, 2160, true)
	if parsed.Score <= parsedWeb.Score {
		t.Fatalf("expected 2160p remux (%d) to outrank 1080p web (%d)", parsed.Score, parsedWeb.Score)
	}
}

func TestParseReleaseFiltersTrailersAndWrongEpisode(t *testing.T) {
	req := playback.ResolveRequest{Kind: "tv", ID: 1396, Season: 1, Episode: 1}
	trailer := indexerStream{
		Name:     "Trailer",
		Title:    "Breaking Bad S01E01 Official Trailer",
		InfoHash: "a584351126afcf50d32be068f3c9a62550d41ecc",
	}
	if _, ok := parseRelease(trailer, "Torrentio", req); ok {
		t.Fatal("trailer should be filtered")
	}
	wrongEpisode := indexerStream{
		Name:     "4k",
		Title:    "Breaking Bad S01E02 Cat's in the Bag",
		InfoHash: "a584351126afcf50d32be068f3c9a62550d41ecc",
		BehaviorHints: struct {
			Filename  string `json:"filename"`
			VideoSize int64  `json:"videoSize"`
		}{Filename: "Breaking Bad S01E02.mkv"},
	}
	if _, ok := parseRelease(wrongEpisode, "Torrentio", req); ok {
		t.Fatal("wrong episode should be filtered")
	}
	matching := indexerStream{
		Name:     "4k",
		Title:    "Breaking Bad S01 2160P H265",
		InfoHash: "a584351126afcf50d32be068f3c9a62550d41ecc",
		BehaviorHints: struct {
			Filename  string `json:"filename"`
			VideoSize int64  `json:"videoSize"`
		}{Filename: "Breaking Bad S01E01 Pilot.mkv"},
	}
	if _, ok := parseRelease(matching, "Torrentio", req); !ok {
		t.Fatal("matching episode should pass")
	}
}

func TestPickCachedFilePrefersEpisode(t *testing.T) {
	req := playback.ResolveRequest{Kind: "tv", Season: 1, Episode: 2}
	files := []torboxFile{
		{ID: 1, Name: "Show.S01E01.mkv", Size: 4 << 30},
		{ID: 2, Name: "Show.S01E02.mkv", Size: 3 << 30},
		{ID: 3, Name: "Show.S01E02.srt", Size: 40 << 10},
	}
	file, ok := pickCachedFile(files, Release{Resolution: 1080}, req)
	if !ok || file.ID != 2 {
		t.Fatalf("expected S01E02 video file (id 2), got %+v ok=%v", file, ok)
	}
}

func TestCanDirectPlay(t *testing.T) {
	if !canDirectPlay("movie.2024.1080p.WEB-DL.H264.AAC.mp4", "", Release{AVC: true, AAC: true}) {
		t.Fatal("h264/aac mp4 should be direct playable")
	}
	if canDirectPlay("movie.remux.mkv", "", Release{Remux: true, HEVC: true, TrueHD: true}) {
		t.Fatal("HEVC remux MKV must not be marked direct playable")
	}
	if canDirectPlay("movie.2160p.DV.mp4", "", Release{AVC: true, DV: true}) {
		t.Fatal("DV file must not be marked direct playable for web")
	}
}

func TestParseIndexers(t *testing.T) {
	parsed := ParseIndexers("Torrentio=https://torrentio.strem.fun/stream,https://example.com/stream")
	if len(parsed) != 2 || parsed[0].Name != "Torrentio" || parsed[1].Name != "example.com" {
		t.Fatalf("unexpected parse result: %+v", parsed)
	}
	if len(ParseIndexers("")) != 3 {
		t.Fatal("empty config should return torrentio, comet and stremthru defaults")
	}
}

func TestParseThePirateBayRelease(t *testing.T) {
	stream := indexerStream{
		Name:     "ThePirateBay",
		Title:    "Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.TrueHD.7.1.Atmos-FraMeSToR.mkv\n👤 694",
		InfoHash: "eee7f700c17bb89a63d0991ebb5f0b20de1b1d69",
	}
	stream.BehaviorHints.Filename = "Dune.Part.Two.2024.2160p.UHD.BluRay.REMUX.DV.HDR.HEVC.TrueHD.7.1.Atmos-FraMeSToR.mkv"
	stream.BehaviorHints.VideoSize = 64290000000
	release, ok := parseRelease(stream, "TPB", playback.ResolveRequest{Kind: "movie"})
	if !ok {
		t.Fatal("expected TPB release to parse")
	}
	if release.Seeders != 694 || release.Resolution != 2160 || !release.Remux || !release.DV || !release.HEVC || !release.TrueHD {
		t.Fatalf("unexpected parsed TPB release: %+v", release)
	}
	if release.SizeGB < 64 || release.SizeGB > 65 {
		t.Fatalf("unexpected size: %v", release.SizeGB)
	}
}

func TestEZTVEpisodeFilter(t *testing.T) {
	req := playback.ResolveRequest{Kind: "tv", Season: 1, Episode: 2}
	row := eztvRow{
		Hash:      "1697fa425af41580da18a07b3dd0bc6b589c51a0",
		Filename:  "Show.S01E02.1080p.WEB.h264-GRP.mkv",
		Seeds:     120,
		Season:    1,
		Episode:   2,
		SizeBytes: 1234567890,
	}
	stream := indexerStream{
		Name:     "EZTV",
		Title:    fmt.Sprintf("%s\n👤 %d", row.Filename, row.Seeds),
		InfoHash: row.Hash,
	}
	stream.BehaviorHints.Filename = row.Filename
	release, ok := parseRelease(stream, "EZTV", req)
	if !ok || release.Seeders != 120 || release.Resolution != 1080 {
		t.Fatalf("unexpected EZTV release: %+v ok=%v", release, ok)
	}
	// A different episode must be filtered by parseRelease.
	other := indexerStream{
		Name:     "EZTV",
		Title:    "Show.S01E03.1080p.WEB.h264-GRP.mkv\n👤 50",
		InfoHash: row.Hash,
	}
	other.BehaviorHints.Filename = "Show.S01E03.1080p.WEB.h264-GRP.mkv"
	if _, ok := parseRelease(other, "EZTV", req); ok {
		t.Fatal("expected wrong episode to be rejected")
	}
}

func TestParseReleaseTrackers(t *testing.T) {
	stream := indexerStream{
		Name:     "Torrentio",
		InfoHash: "00ea04ed2103da30ca83db62dbe5a3f5e6e5281c",
		Sources: []string{
			"tracker:udp://tracker.opentrackr.org:1337/announce",
			"dht:00ea04ed2103da30ca83db62dbe5a3f5e6e5281c",
			"tracker:udp://open.stealth.si:80/announce",
			"tracker:file:///etc/passwd",
		},
	}
	release, ok := parseRelease(stream, "Torrentio", playback.ResolveRequest{Kind: "movie"})
	if !ok {
		t.Fatal("expected release to parse")
	}
	if len(release.Trackers) != 2 || release.Trackers[0] != "udp://tracker.opentrackr.org:1337/announce" || release.Trackers[1] != "udp://open.stealth.si:80/announce" {
		t.Fatalf("unexpected trackers: %+v", release.Trackers)
	}
}

func TestParseReleaseSeeders(t *testing.T) {
	stream := indexerStream{
		Name:     "Torrentio",
		Title:    "Dune: Part Two (2024) 2160p\n👤 694 💾 85.37 GB ⚙️ EXT",
		InfoHash: "eee7f700c17bb89a63d0991ebb5f0b20de1b1d69",
	}
	release, ok := parseRelease(stream, "Torrentio", playback.ResolveRequest{Kind: "movie"})
	if !ok || release.Seeders != 694 {
		t.Fatalf("seeders = %d ok=%v", release.Seeders, ok)
	}
	scoreRelease(&release, 2160, true)
	low := release
	low.Seeders = 0
	scoreRelease(&low, 2160, true)
	if release.Score <= low.Score {
		t.Fatalf("expected seed bonus: %d <= %d", release.Score, low.Score)
	}
}

func TestParseReleaseResolutionPrefersFilenameOverIndexerName(t *testing.T) {
	stream := indexerStream{
		Name:        "[TORRENT🧲] Comet 2160p",
		Description: "📄 Avengers Doomsday (2026) [1440p] WEB-DL 4K [Latino-Inglés] vip.hdlatino.us.mkv\n⭐ WEB-DL\n👤 0 💾 9.5 GB",
		InfoHash:    "d859c744bba79c5a6b94b73ec2d7f571966db5b6",
	}
	stream.BehaviorHints.Filename = "Avengers Doomsday (2026) [1440p] WEB-DL 4K [Latino-Inglés] vip.hdlatino.us.mkv"
	release, ok := parseRelease(stream, "Comet", playback.ResolveRequest{Kind: "movie"})
	if !ok {
		t.Fatal("expected release to parse")
	}
	if release.Resolution != 1440 {
		t.Fatalf("resolution = %d, want 1440 from filename/title instead of Comet display name", release.Resolution)
	}
}
