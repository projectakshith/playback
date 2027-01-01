import type { PlaybackPlan, StreamSource, SubtitleTrack } from "@/features/player/types";

export const DOOMSDAY_TITLE_ID = "movie-1003596";

const MOVENERDS_STREAM =
  "https://api.movenerds.space/api/stream?tmdbId=1003596&type=movie&title=Avengers%3A%20Doomsday&year=2026&language=en";

type MovenerdsSource = {
  id?: string;
  name?: string;
  url?: string;
  type?: string;
  quality?: string;
  is4K?: boolean;
};

type MovenerdsResponse = {
  success?: boolean;
  activeProvider?: string;
  title?: string;
  year?: number;
  primarySources?: MovenerdsSource[];
  subtitles?: unknown[];
};

export async function fetchDoomsdaySources(): Promise<{
  success: boolean;
  activeProvider: string;
  sources: MovenerdsSource[];
}> {
  const upstream = await fetch(MOVENERDS_STREAM, {
    cache: "no-store",
    headers: {
      Origin: "https://movenerds.space",
      Referer: "https://movenerds.space/",
      Accept: "application/json",
      "User-Agent":
        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36",
    },
  });
  if (!upstream.ok) {
    throw new Error(`Movenerds returned HTTP ${upstream.status}`);
  }
  const data = (await upstream.json()) as MovenerdsResponse;
  const sources = (data.primarySources ?? []).filter((source) => Boolean(source.url));
  return {
    success: Boolean(data.success) && sources.length > 0,
    activeProvider: data.activeProvider ?? "",
    sources,
  };
}

export async function buildDoomsdayPlan(origin: string): Promise<PlaybackPlan> {
  const base = origin.replace(/\/$/, "");
  const subtitles: SubtitleTrack[] = [
    {
      id: "doomsday-en",
      label: "English",
      language: "en",
      url: `${base}/doomsday-en.vtt`,
      format: "vtt",
    },
  ];

  try {
    const result = await fetchDoomsdaySources();
    if (!result.success) throw new Error("No Movenerds sources available");

    const directSources = result.sources.filter((source) => {
      try {
        return new URL(source.url ?? "").hostname !== "api.movenerds.space";
      } catch {
        return false;
      }
    });
    const picked = directSources.length > 0 ? directSources : result.sources;
    const sources: StreamSource[] = picked.slice(0, 4).map((source, index) => ({
      id: `movenerds-${source.id ?? index}`,
      label: `Movenerds · ${source.name ?? `Source ${index + 1}`}`,
      type: source.type === "mp4" ? "mp4" : "hls",
      // Play browser-safe CDN streams directly so video bytes never spend Worker CPU.
      url: source.url ?? "",
      quality: source.quality ?? (source.is4K ? "2160p" : ""),
      subtitles,
    }));

    if (sources.length === 0) throw new Error("No Movenerds sources available");

    return {
      titleId: DOOMSDAY_TITLE_ID,
      mode: "live",
      sources,
      skipSegments: [],
    };
  } catch {
    return {
      titleId: DOOMSDAY_TITLE_ID,
      mode: "unavailable",
      sources: [],
      skipSegments: [],
    };
  }
}
