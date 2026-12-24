package subtitles

import "testing"

func TestSubtitleReleaseScorePrefersHighResolutionMatches(t *testing.T) {
	uhd := subtitleReleaseScore(
		"Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.DV.HDR.H.265-FLUX.en.srt",
		"Dune.Part.Two.2024.2160p.WEB-DL.DDP5.1.Atmos.DV.HDR.H.265-FLUX", "")
	remux := subtitleReleaseScore("Dune.Part.Two.2024.UHD.BluRay.2160p.TrueHD.REMUX.srt", "", "")
	hd := subtitleReleaseScore("Dune.Part.Two.2024.1080p.WEB-DL.H264.srt", "", "")
	cam := subtitleReleaseScore("Dune.Part.Two.2024.HDTS.x264.srt", "", "")
	if !(uhd > hd && remux > hd && hd > cam) {
		t.Fatalf("unexpected scores: uhd=%d remux=%d hd=%d cam=%d", uhd, remux, hd, cam)
	}
	forced := subtitleReleaseScore("Dune.2024.1080p.WEB-DL.forced.srt", "", "")
	normal := subtitleReleaseScore("Dune.2024.1080p.WEB-DL.srt", "", "")
	if forced >= normal {
		t.Fatalf("forced track should rank below complete track: forced=%d normal=%d", forced, normal)
	}
}

func TestSubtitleMatchesEpisode(t *testing.T) {
	cases := []struct {
		name            string
		file, release   string
		season, episode int
		want            bool
	}{
		{"exact SxxEyy", "Show.S01E02.1080p.mkv.srt", "Show.S01E02.1080p", 1, 2, true},
		{"wrong SxxEyy", "Show.S01E03.1080p.mkv.srt", "Show.S01E03.1080p", 1, 2, false},
		{"alt NxNN", "Show.1x02.srt", "", 1, 2, true},
		{"wrong alt", "Show.1x03.srt", "", 1, 2, false},
		{"season only release", "Show.S01.dvdrip.srt", "Show.S01.dvdrip", 1, 2, true},
		{"no marker", "Show.Pilot.srt", "", 1, 2, true},
		{"movie no season", "Dune.2024.srt", "", 0, 0, true},
	}
	for _, tc := range cases {
		if got := subtitleMatchesEpisode(tc.file, tc.release, tc.season, tc.episode); got != tc.want {
			t.Errorf("%s: subtitleMatchesEpisode = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSelectExternalCandidatesKeepsLanguagesAndMatchingTracks(t *testing.T) {
	candidates := []externalCandidate{
		{idPrefix: "opensub", sourceLabel: "OpenSubtitles", lang: "eng", url: "https://s/eng-cam.srt", fileName: "Movie.2024.HDTS.srt", matchScore: subtitleReleaseScore("Movie.2024.HDTS.srt", "", "")},
		{idPrefix: "opensub", sourceLabel: "OpenSubtitles", lang: "spa", url: "https://s/spa.srt", fileName: "Movie.2024.1080p.WEB-DL.srt", matchScore: subtitleReleaseScore("Movie.2024.1080p.WEB-DL.srt", "", "")},
		{idPrefix: "opensub", sourceLabel: "OpenSubtitles", lang: "fra", url: "https://s/fra.srt", fileName: "Movie.2024.1080p.WEB-DL.srt", matchScore: subtitleReleaseScore("Movie.2024.1080p.WEB-DL.srt", "", "")},
		{idPrefix: "subsense-ytssubs", sourceLabel: "YTS Subs", lang: "eng", url: "https://s/eng-yts.srt", fileName: "Movie.2024.2160p.WEB-DL.srt", sourceRank: 1, matchScore: subtitleReleaseScore("Movie.2024.2160p.WEB-DL.srt", "", "")},
		{idPrefix: "subsense-subdl", sourceLabel: "SubDL", lang: "eng", url: "https://s/eng-subdl.srt", fileName: "Movie.2024.720p.WEBRip.srt", sourceRank: 2, matchScore: subtitleReleaseScore("Movie.2024.720p.WEBRip.srt", "", "")},
	}
	got := selectExternalCandidates(candidates, 4)
	if len(got) != 4 {
		t.Fatalf("got %d candidates, want 4: %+v", len(got), got)
	}
	// All three languages are represented; the extra slot goes to the best
	// remaining English match (not the HDTS camera track), and English stays
	// on top ahead of Spanish and French.
	wantURLs := []string{"https://s/eng-yts.srt", "https://s/eng-subdl.srt", "https://s/spa.srt", "https://s/fra.srt"}
	for i, want := range wantURLs {
		if got[i].url != want {
			t.Fatalf("position %d: got %s, want %s (%+v)", i, got[i].url, want, got)
		}
	}
}
