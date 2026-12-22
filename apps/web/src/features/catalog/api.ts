import { featuredTitles, getRelatedTitles, getTitle, getTitlesByKind } from "./catalog";
import type { FeedPageResponse, HomeFeedResponse, PersonDetail, TitleDetailResponse } from "./types";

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
      signal: AbortSignal.timeout(3000),
    });
    if (response.ok) {
      return (await response.json()) as HomeFeedResponse;
    }
  } catch {
    // Fall back to the local curated catalog when the Go backend is not running.
  }

  return {
    seed: "local",
    source: "local",
    proxied: false,
    hero: featuredTitles,
    continue: [],
    top: featuredTitles,
    providers: [{ id: "catalog", name: "Playback Curated" }],
    feed: [
      { id: "discover-shows", title: "Discover TV shows", href: "/shows", titles: getTitlesByKind("series") },
      { id: "explore-movies", title: "Explore movies", href: "/movies", titles: getTitlesByKind("movie") },
    ],
  };
}

export async function fetchFeedPage(cursor: number, seed?: string, seen: string[] = []): Promise<FeedPageResponse | null> {
  try {
    const params = new URLSearchParams({ cursor: String(cursor), limit: "2" });
    if (seed) params.set("seed", seed);
    if (seen.length) params.set("seen", seen.join(","));

    const response = await fetch(`${API_BASE}/api/feed?${params.toString()}`, {
      cache: "no-store",
      signal: AbortSignal.timeout(4000),
    });
    if (!response.ok) return null;
    return (await response.json()) as FeedPageResponse;
  } catch {
    return null;
  }
}

export async function fetchTitleDetail(id: string): Promise<TitleDetailResponse | null> {
  try {
    const response = await fetch(`${API_BASE}/api/titles/${encodeURIComponent(id)}`, {
      next: { revalidate: 120 },
      signal: AbortSignal.timeout(3000),
    });
    if (response.ok) {
      return (await response.json()) as TitleDetailResponse;
    }
  } catch {
    // Fall back to the local curated catalog.
  }

  const local = getTitle(id);
  if (!local) return null;
  return {
    title: local,
    related: getRelatedTitles(local.id),
    source: "local",
  };
}

export async function fetchPersonDetail(id: string): Promise<PersonDetail | null> {
  try {
    const response = await fetch(`${API_BASE}/api/people/${encodeURIComponent(id)}`, {
      next: { revalidate: 300 },
      signal: AbortSignal.timeout(5000),
    });
    if (!response.ok) return null;
    return (await response.json()) as PersonDetail;
  } catch {
    return null;
  }
}
