package model

// SubtitleTrack describes a WebVTT or SRT subtitle file attached to a stream.
type SubtitleTrack struct {
	ID       string            `json:"id"`
	Label    string            `json:"label"`
	Language string            `json:"language"`
	URL      string            `json:"url"`
	Format   string            `json:"format,omitempty"`
	Headers  map[string]string `json:"headers,omitempty"`
}

// StreamSource is a normalized playback source consumed by the custom HLS/MP4 player.
type StreamSource struct {
	ID        string            `json:"id"`
	Label     string            `json:"label"`
	Type      string            `json:"type"` // "hls" or "mp4"
	URL       string            `json:"url"`
	Quality   string            `json:"quality,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Subtitles []SubtitleTrack   `json:"subtitles,omitempty"`
	Demo      bool              `json:"demo,omitempty"`
}

// SkipSegment marks intro, recap, or credits ranges on the player timeline.
type SkipSegment struct {
	Type    string `json:"type"` // "intro", "recap", or "credits"
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	Source  string `json:"source,omitempty"`
}

// PlaybackPlan is returned by GET /api/playback/{id}.
type PlaybackPlan struct {
	TitleID      string         `json:"titleId"`
	Mode         string         `json:"mode"` // "live" or "preview"
	Sources      []StreamSource `json:"sources"`
	SkipSegments []SkipSegment  `json:"skipSegments"`
}
