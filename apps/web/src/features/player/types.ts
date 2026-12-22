export interface SubtitleTrack {
  id: string;
  label: string;
  language: string;
  url: string;
  format?: string;
}

export interface StreamSource {
  id: string;
  label: string;
  type: "hls" | "mp4";
  url: string;
  quality?: string;
  headers?: Record<string, string>;
  subtitles?: SubtitleTrack[];
  demo?: boolean;
  /** Growing HLS event playlists (local torrent remux) report a short initial duration. */
  skipRuntimeCheck?: boolean;
  /** Absolute title time represented by local time zero in a remux session. */
  timelineOffsetSeconds?: number;
  /** Live broadcast (sports stream): player shows live edge UI instead of VOD seekbar. */
  live?: boolean;
}

export interface SkipSegment {
  type: "intro" | "recap" | "credits";
  startMs: number;
  endMs: number;
  source?: string;
}

export interface PlaybackPlan {
  titleId: string;
  mode: "live" | "preview" | "unavailable";
  sources: StreamSource[];
  skipSegments: SkipSegment[];
}

export interface QualityOption {
  index: number; // -1 for Auto ABR
  label: string;
  height: number;
  bitrateKbps?: number;
}

export interface AudioOption {
  id: number;
  name: string;
  lang: string;
}
