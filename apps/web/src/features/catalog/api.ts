import { DOOMSDAY_DETAIL, DOOMSDAY_ID } from "@/features/catalog/doomsday";
import type { EpisodeSummary, FeedPageResponse, HomeFeedResponse, HubResponse, MediaKind, MediaTitle, PersonDetail, TitleDetailResponse } from "./types";

const API_BASE = (
  process.env.BACKEND_URL
  ?? process.env.NEXT_PUBLIC_API_URL
  ?? "http://localhost:8080"
).replace(/\/$/, "");

export function getApiBase() {
  return API_BASE;
}

export async function fetchHomeFeed(): Promise<HomeFeedResponse> {
  try {
    const response = await fetch(`${API_BASE}/api/app/home`, {
      next: { revalidate: 120 },
      signal: AbortSignal.timeout(6000),
    });
    if (response.ok) {
      return (await response.json()) as HomeFeedResponse;
    }
  } catch {
    // Return empty state if the Go backend is temporarily unavailable.
  }

  return {
    seed: "offline",
    source: "offline",
    proxied: false,
    hero: [],
    continue: [],
    top: [],
    providers: [],
    feed: [],
  };
}

export async function fetchTitles(kind?: MediaKind): Promise<MediaTitle[]> {
  try {
    const params = new URLSearchParams();
    if (kind) params.set("kind", kind);
    const query = params.toString();
    const response = await fetch(`${API_BASE}/api/titles${query ? `?${query}` : ""}`, {
      next: { revalidate: 120 },
      signal: AbortSignal.timeout(6000),
    });
    if (!response.ok) return [];
    const data = (await response.json()) as { titles?: MediaTitle[] };
    return data.titles ?? [];
  } catch {
    return [];
  }
}

export async function fetchAnime(): Promise<MediaTitle[]> {
  try {
    const response = await fetch(`${API_BASE}/api/anime`, {
      next: { revalidate: 300 },
      signal: AbortSignal.timeout(8000),
    });
    if (!response.ok) return [];
    const data = (await response.json()) as { titles?: MediaTitle[] };
    return data.titles ?? [];
  } catch {
    return [];
  }
}

export async function fetchFeedPage(cursor: number, seed?: string, seen: string[] = []): Promise<FeedPageResponse | null> {
  try {
    const params = new URLSearchParams({ cursor: String(cursor), limit: "2" });
    if (seed) params.set("seed", seed);
    if (seen.length) params.set("seen", seen.join(","));

    const response = await fetch(`${API_BASE}/api/feed?${params.toString()}`, {
      cache: "no-store",
      signal: AbortSignal.timeout(5000),
    });
    if (!response.ok) return null;
    return (await response.json()) as FeedPageResponse;
  } catch {
    return null;
  }
}

export async function fetchTitleDetail(id: string): Promise<TitleDetailResponse | null> {
  if (id === DOOMSDAY_ID) return DOOMSDAY_DETAIL;
  try {
    const response = await fetch(`${API_BASE}/api/titles/${encodeURIComponent(id)}`, {
      next: { revalidate: 300 },
      signal: AbortSignal.timeout(6000),
    });
    if (!response.ok) return null;
    return (await response.json()) as TitleDetailResponse;
  } catch {
    return null;
  }
}

export async function fetchPersonDetail(id: string): Promise<PersonDetail | null> {
  try {
    const response = await fetch(`${API_BASE}/api/people/${encodeURIComponent(id)}`, {
      next: { revalidate: 300 },
      signal: AbortSignal.timeout(6000),
    });
    if (!response.ok) return null;
    return (await response.json()) as PersonDetail;
  } catch {
    return null;
  }
}


export async function fetchHub(section: "movies" | "shows" | "anime", genre?: string): Promise<HubResponse | null> {
  try {
    const params = new URLSearchParams();
    if (genre && genre.toLowerCase() !== "all") params.set("genre", genre);
    const qs = params.toString();
    const response = await fetch(`${API_BASE}/api/hub/${section}${qs ? `?${qs}` : ""}`, {
      next: { revalidate: 300 },
      signal: AbortSignal.timeout(10000),
    });
    if (!response.ok) return null;
    return (await response.json()) as HubResponse;
  } catch {
    return null;
  }
}

export async function fetchSeasonEpisodes(
  titleId: string,
  season: number,
  signal?: AbortSignal,
): Promise<EpisodeSummary[]> {
  const response = await fetch(
    `${API_BASE}/api/titles/${encodeURIComponent(titleId)}/seasons/${season}`,
    { signal },
  );
  if (!response.ok) throw new Error(`season HTTP ${response.status}`);
  const data = (await response.json()) as { episodes?: EpisodeSummary[] };
  return data.episodes ?? [];
}
