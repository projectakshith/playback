"use client";

import { useMemo, useSyncExternalStore } from "react";
import type { SavedSource } from "./source-quality";

export interface ContinueWatchingItem {
  id: string;
  title: string;
  kind: "movie" | "series";
  artwork: string;
  currentTime: number;
  duration: number;
  subtitle?: string;
  /** Distinguishes episodes of the same series (e.g. "s1e2"). */
  episodeKey?: string;
  season?: number;
  episode?: number;
  /** Last working source profile; lets resume keep the same provider/quality. */
  source?: SavedSource;
  updatedAt: number;
}

const storageKey = "playback:continue-watching";
const changeEvent = "playback:continue-watching-change";
const emptySnapshot = "[]";
let fallbackSnapshot = emptySnapshot;

function getSnapshot() {
  try {
    return window.localStorage.getItem(storageKey) ?? emptySnapshot;
  } catch {
    return fallbackSnapshot;
  }
}

function getServerSnapshot() {
  return emptySnapshot;
}

function subscribe(listener: () => void) {
  window.addEventListener("storage", listener);
  window.addEventListener(changeEvent, listener);
  return () => {
    window.removeEventListener("storage", listener);
    window.removeEventListener(changeEvent, listener);
  };
}

function parseItems(value: string): ContinueWatchingItem[] {
  try {
    const parsed: unknown = JSON.parse(value);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter(
      (item): item is ContinueWatchingItem =>
        Boolean(item) &&
        typeof item === "object" &&
        typeof (item as ContinueWatchingItem).id === "string" &&
        typeof (item as ContinueWatchingItem).title === "string" &&
        typeof (item as ContinueWatchingItem).artwork === "string" &&
        typeof (item as ContinueWatchingItem).currentTime === "number" &&
        typeof (item as ContinueWatchingItem).duration === "number",
    );
  } catch {
    return [];
  }
}

function writeItems(items: ContinueWatchingItem[]) {
  const next = JSON.stringify(items.slice(0, 12));
  fallbackSnapshot = next;
  try {
    window.localStorage.setItem(storageKey, next);
  } catch {
    // Keep in-memory snapshot if storage is unavailable.
  }
  window.dispatchEvent(new Event(changeEvent));
}

export function useContinueWatching(): ContinueWatchingItem[] {
  return parseItems(useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot));
}

/** Live view of a single title/episode's saved progress (null if none). */
export function useWatchProgress(id: string, episodeKey = ""): ContinueWatchingItem | null {
  const raw = useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
  return useMemo(
    () => parseItems(raw).find((item) => sameEntry(item, { id, episodeKey })) ?? null,
    [raw, id, episodeKey],
  );
}

function sameEntry(item: ContinueWatchingItem, entry: { id: string; episodeKey?: string }) {
  return item.id === entry.id && (item.episodeKey ?? "") === (entry.episodeKey ?? "");
}

function itemEntry(entry: { id: string; episodeKey?: string }) {
  return { id: entry.id, episodeKey: entry.episodeKey ?? "" };
}

/** Returns the saved resume position (seconds) for a title/episode, or null. */
export function getWatchProgress(id: string, episodeKey = ""): ContinueWatchingItem | null {
  if (typeof window === "undefined") return null;
  const match = parseItems(getSnapshot()).find((item) => sameEntry(item, { id, episodeKey }));
  return match ?? null;
}

export function saveWatchProgress(entry: Omit<ContinueWatchingItem, "updatedAt">) {
  if (!Number.isFinite(entry.duration) || entry.duration <= 0) return;
  if (entry.currentTime < 10) return;

  const progress = entry.currentTime / entry.duration;
  const items = parseItems(getSnapshot());
  const existing = items.find((item) => sameEntry(item, itemEntry(entry)));
  const current = items.filter((item) => !sameEntry(item, entry));

  // Drop finished titles (>95% watched) from the Continue watching shelf.
  if (progress >= 0.95) {
    writeItems(current);
    return;
  }

  // Callers may omit the source (e.g. while a local remux source is active);
  // keep the last cloud provider profile in that case.
  writeItems([{ ...entry, source: entry.source ?? existing?.source, updatedAt: Date.now() }, ...current]);
}

export function removeContinueWatching(id: string) {
  const next = parseItems(getSnapshot()).filter((item) => item.id !== id);
  writeItems(next);
}

export function formatRemaining(currentTime: number, duration: number): string {
  const left = Math.max(0, Math.floor(duration - currentTime));
  const h = Math.floor(left / 3600);
  const m = Math.max(1, Math.floor((left % 3600) / 60));
  return h > 0 ? `${h}h ${m}m left` : `${m}m left`;
}
