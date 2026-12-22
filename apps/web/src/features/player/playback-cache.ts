"use client";

import type { PlaybackPlan } from "./types";

const API_BASE = (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/$/, "");
const CACHE_TTL_MS = 5 * 60 * 1000;

interface CacheEntry {
  plan: PlaybackPlan;
  expiresAt: number;
}

export interface PrefetchTarget {
  id: string;
  title: string;
  year?: number;
  isSeries?: boolean;
  season?: number;
  episode?: number;
}

const planCache = new Map<string, CacheEntry>();
const inFlight = new Map<string, Promise<PlaybackPlan | null>>();
const warmedManifests = new Set<string>();

export function buildPlaybackKey(id: string, season = 1, episode = 1): string {
  return `${id}:${season}:${episode}`;
}

export function shouldPrefetch(): boolean {
  if (typeof window === "undefined" || typeof navigator === "undefined") return false;
  const conn = (navigator as Navigator & {
    connection?: { saveData?: boolean; effectiveType?: string };
  }).connection;
  if (!conn) return true;
  if (conn.saveData) return false;
  if (conn.effectiveType === "slow-2g" || conn.effectiveType === "2g") return false;
  return true;
}

export function getCachedPlaybackPlan(key: string): PlaybackPlan | null {
  const entry = planCache.get(key);
  if (!entry) return null;
  if (Date.now() >= entry.expiresAt) {
    planCache.delete(key);
    return null;
  }
  return entry.plan;
}

export function storePlaybackPlan(key: string, plan: PlaybackPlan): void {
  // Never cache empty/unavailable responses so retries always re-query providers.
  if (!plan.sources || plan.sources.length === 0) return;
  planCache.set(key, { plan, expiresAt: Date.now() + CACHE_TTL_MS });
}

export function getInFlightPlaybackPlan(key: string): Promise<PlaybackPlan | null> | null {
  return inFlight.get(key) ?? null;
}

function buildPlanQuery(target: PrefetchTarget): string {
  const query = new URLSearchParams({ title: target.title });
  if (target.year && target.year > 0) query.set("year", String(target.year));
  if (target.isSeries) {
    query.set("season", String(target.season ?? 1));
    query.set("episode", String(target.episode ?? 1));
  }
  return query.toString();
}

// Warm only the lightweight HLS manifest (a few KB) plus first media sub-playlist,
// never downloading heavy video segments speculatively.
async function warmManifest(url: string): Promise<void> {
  if (!url || warmedManifests.has(url)) return;
  warmedManifests.add(url);
  try {
    const res = await fetch(url, { mode: "cors", credentials: "omit" });
    if (!res.ok) return;
    const text = await res.text();
    const lines = text.split(/\r?\n/);
    const firstVariant = lines.find((line) => line.trim() && !line.trim().startsWith("#"));
    if (firstVariant && firstVariant.includes(".m3u8")) {
      const resolved = new URL(firstVariant.trim(), url).toString();
      if (!warmedManifests.has(resolved)) {
        warmedManifests.add(resolved);
        void fetch(resolved, { mode: "cors", credentials: "omit" }).catch(() => {});
      }
    }
  } catch {
    // Speculative warmup failures are intentionally silent.
  }
}

export function prefetchPlaybackPlan(target: PrefetchTarget, force = false): void {
  if (!force && !shouldPrefetch()) return;
  const season = target.season ?? 1;
  const episode = target.episode ?? 1;
  const key = buildPlaybackKey(target.id, season, episode);
  if (getCachedPlaybackPlan(key) || inFlight.has(key)) return;

  const url = `${API_BASE}/api/playback/${encodeURIComponent(target.id)}?${buildPlanQuery(target)}`;
  const promise = fetch(url)
    .then(async (res) => {
      if (!res.ok) return null;
      const plan = (await res.json()) as PlaybackPlan;
      if (plan.sources && plan.sources.length > 0) {
        storePlaybackPlan(key, plan);
        const top = plan.sources[0];
        if (top && top.type === "hls" && top.url) {
          void warmManifest(top.url);
        }
      }
      return plan;
    })
    .catch(() => null)
    .finally(() => {
      inFlight.delete(key);
    });

  inFlight.set(key, promise);
}
