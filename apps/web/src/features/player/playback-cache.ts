"use client";

import type { PlaybackPlan } from "./types";
import type { ProviderProgress, ProviderStatus } from "./providers";
import { schedulePlaybackPreflight } from "./source-preflight";

const API_BASE = (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/$/, "");
const CACHE_TTL_MS = 5 * 60 * 1000;

interface CacheEntry {
  plan: PlaybackPlan;
  expiresAt: number;
}

interface ProgressEvent {
  type: "provider" | "done";
  provider?: string;
  status?: ProviderStatus;
  sources?: number;
  latencyMs?: number;
  error?: string;
  plan?: PlaybackPlan;
}

export interface PrefetchTarget {
  id: string;
  title: string;
  year?: number;
  isSeries?: boolean;
  season?: number;
  episode?: number;
}

export interface PlaybackSessionSnapshot {
  providers: Record<string, ProviderProgress>;
  plan: PlaybackPlan | null;
  done: boolean;
  startedAt: number;
}

interface ActiveSession extends PlaybackSessionSnapshot {
  listeners: Set<(snap: PlaybackSessionSnapshot) => void>;
}

const planCache = new Map<string, CacheEntry>();
const activeSessions = new Map<string, ActiveSession>();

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
  if (!plan.sources || plan.sources.length === 0) return;
  planCache.set(key, { plan, expiresAt: Date.now() + CACHE_TTL_MS });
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

function notify(session: ActiveSession) {
  const snapshot: PlaybackSessionSnapshot = {
    providers: { ...session.providers },
    plan: session.plan,
    done: session.done,
    startedAt: session.startedAt,
  };
  for (const listener of session.listeners) {
    listener(snapshot);
  }
}

export function getOrStartPlaybackSession(target: PrefetchTarget): ActiveSession {
  const season = target.season ?? 1;
  const episode = target.episode ?? 1;
  const key = buildPlaybackKey(target.id, season, episode);

  const cached = getCachedPlaybackPlan(key);
  if (cached) {
    void schedulePlaybackPreflight(cached, target);
    return {
      providers: {},
      plan: cached,
      done: true,
      startedAt: Date.now(),
      listeners: new Set(),
    };
  }

  const existing = activeSessions.get(key);
  if (existing) return existing;

  const session: ActiveSession = {
    providers: {},
    plan: null,
    done: false,
    startedAt: Date.now(),
    listeners: new Set(),
  };
  activeSessions.set(key, session);

  const queryString = buildPlanQuery(target);
  const apiBase = target.id === "movie-1003596" ? "" : API_BASE;
  const eventsURL = `${apiBase}/api/playback/events/${encodeURIComponent(target.id)}?${queryString}`;
  const planURL = `${apiBase}/api/playback/${encodeURIComponent(target.id)}?${queryString}`;

  const finish = (plan: PlaybackPlan) => {
    session.plan = plan;
    session.done = true;
    if (plan.sources && plan.sources.length > 0) {
      storePlaybackPlan(key, plan);
      void schedulePlaybackPreflight(plan, target);
    }
    notify(session);
    activeSessions.delete(key);
  };

  const run = async () => {
    try {
      const res = await fetch(eventsURL);
      if (!res.ok || !res.body) throw new Error(`events HTTP ${res.status}`);

      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";
      let donePlan: PlaybackPlan | null = null;

      const handleLine = (raw: string) => {
        const line = raw.trim();
        if (!line) return;
        let event: ProgressEvent;
        try {
          event = JSON.parse(line) as ProgressEvent;
        } catch {
          return;
        }
        if (event.type === "provider" && event.provider) {
          session.providers[event.provider] = {
            ...(session.providers[event.provider] ?? { status: "queued" }),
            status: event.status ?? "queued",
            sources: event.sources,
            latencyMs: event.latencyMs,
            error: event.error,
          };
          notify(session);
        } else if (event.type === "done" && event.plan) {
          donePlan = event.plan;
        }
      };

      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        let newline = buffer.indexOf("\n");
        while (newline >= 0) {
          handleLine(buffer.slice(0, newline));
          buffer = buffer.slice(newline + 1);
          newline = buffer.indexOf("\n");
        }
      }
      buffer += decoder.decode();
      if (buffer.trim()) handleLine(buffer);

      if (donePlan) {
        finish(donePlan);
        return;
      }
    } catch {
      // Fall back to plain JSON plan endpoint if SSE fails.
    }

    try {
      const res = await fetch(planURL);
      if (!res.ok) throw new Error(`plan HTTP ${res.status}`);
      const data = (await res.json()) as PlaybackPlan;
      finish(data);
    } catch {
      finish({ titleId: target.id, mode: "unavailable", sources: [], skipSegments: [] });
    }
  };

  void run();
  return session;
}

export function prefetchPlaybackPlan(target: PrefetchTarget, force = false): void {
  if (!force && !shouldPrefetch()) return;
  void getOrStartPlaybackSession(target);
}
