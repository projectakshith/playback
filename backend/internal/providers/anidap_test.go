package providers

import (
	"strings"
	"testing"
)

func TestAniDapTransformSourceURL(t *testing.T) {
	raw := "https://s-91.megavid.se/i/abc/s/deeznuts.txt"
	if got := transformAniDapURL(raw, "nero"); got != raw {
		t.Fatalf("nero URL should pass through, got %q", got)
	}
	shiro := "https://example.com/video.m3u8"
	got := transformAniDapURL(shiro, "shiro")
	if !strings.HasPrefix(got, "https://hls.dramavideo.se/media/") || !strings.HasSuffix(got, "&origin=https://kem.clvd.xyz/") {
		t.Fatalf("shiro URL not wrapped: %q", got)
	}
	if got := transformAniDapURL("https://vivibebe.site/public/stream/abc/master.m3u8", "yuki"); !strings.HasPrefix(got, "https://hawk.aniwatchtv.site/media/abc/master.m3u8") {
		t.Fatalf("vivibebe URL not rewritten: %q", got)
	}
	if got := transformAniDapURL("https://playeng.animeapps.top/r2/abc/master.m3u8", "yuki"); !strings.HasPrefix(got, "https://bd.aniwatchtv.site/media/abc/master.m3u8") {
		t.Fatalf("playeng URL not rewritten: %q", got)
	}
	if got := transformAniDapURL("https://tools.fast4speed.rsvp/a/b.mp4", "mochi"); got != "https://mp4.24stream.xyz/storage/a/b.mp4" {
		t.Fatalf("mochi URL not rewritten: %q", got)
	}
	if got := transformAniDapURL("/r2/foo/master.m3u8", "beep"); got != "https://bd.aniwatchtv.site/media/foo/master.m3u8" {
		t.Fatalf("beep relative URL not rewritten: %q", got)
	}
}

func TestBuildAniDapSubtitlesFiltersThumbnails(t *testing.T) {
	payload := &aniDapSourcesPayload{}
	payload.Tracks = append(payload.Tracks, struct {
		URL   string `json:"url"`
		Lang  string `json:"lang"`
		Label string `json:"label"`
		Kind  string `json:"kind"`
	}{URL: "https://cdn.example/thumbnails.vtt", Lang: "", Label: "", Kind: "thumbnails"})
	payload.Tracks = append(payload.Tracks, struct {
		URL   string `json:"url"`
		Lang  string `json:"lang"`
		Label string `json:"label"`
		Kind  string `json:"kind"`
	}{URL: "https://cdn.example/eng.vtt", Lang: "eng", Label: "English", Kind: "captions"})
	payload.Tracks = append(payload.Tracks, struct {
		URL   string `json:"url"`
		Lang  string `json:"lang"`
		Label string `json:"label"`
		Kind  string `json:"kind"`
	}{URL: "https://cdn.example/eng.vtt", Lang: "eng", Label: "English", Kind: "captions"})
	subs := buildAniDapSubtitles(payload, "sub", "sora")
	if len(subs) != 1 {
		t.Fatalf("expected one deduped caption track, got %+v", subs)
	}
	if subs[0].ID != "anidap-sub-sora-0" || subs[0].URL != "https://cdn.example/eng.vtt" || subs[0].Label != "English" {
		t.Fatalf("unexpected subtitle: %+v", subs[0])
	}
}
