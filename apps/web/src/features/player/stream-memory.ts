import type { StreamSource } from "./types";
import { toSavedSource, type SavedSource } from "./source-quality";

export interface StreamMemoryContext {
  id: string;
  isSeries: boolean;
  season?: number;
  episode?: number;
}

interface StreamMemoryStore {
  titles: Record<string, SavedSource>;
  series: Record<string, SavedSource>;
}

const KEY = "playback:stream-memory:v1";
const TTL_MS = 30 * 24 * 60 * 60 * 1000;
const MAX_TITLES = 80;
const MAX_SERIES = 40;

let cachedRaw: string | null = null;
let cachedStore: StreamMemoryStore | null = null;

function emptyStore(): StreamMemoryStore {
  return { titles: {}, series: {} };
}

export function titleMemoryKey(context: StreamMemoryContext): string {
  if (!context.isSeries) return context.id;
  return `${context.id}:s${context.season ?? 1}e${context.episode ?? 1}`;
}

export function seriesMemoryKey(context: StreamMemoryContext): string | null {
  return context.isSeries ? context.id : null;
}

function validSaved(value: unknown, now: number): value is SavedSource {
  if (!value || typeof value !== "object") return false;
  const saved = value as Partial<SavedSource>;
  return (
    typeof saved.provider === "string" &&
    (saved.type === "hls" || saved.type === "mp4") &&
    typeof saved.tier === "string" &&
    typeof saved.profileKey === "string" &&
    typeof saved.matchKey === "string" &&
    typeof saved.updatedAt === "number" &&
    now - saved.updatedAt < TTL_MS
  );
}

function parseStore(raw: string, now: number): StreamMemoryStore {
  try {
    const parsed = JSON.parse(raw) as Partial<StreamMemoryStore>;
    const keep = (entries: unknown): Record<string, SavedSource> => {
      if (!entries || typeof entries !== "object") return {};
      const out: Record<string, SavedSource> = {};
      for (const [key, value] of Object.entries(entries)) {
        if (validSaved(value, now)) out[key] = value;
      }
      return out;
    };
    return { titles: keep(parsed.titles), series: keep(parsed.series) };
  } catch {
    return emptyStore();
  }
}

function readStore(now = Date.now()): StreamMemoryStore {
  if (typeof window === "undefined") return emptyStore();
  try {
    const raw = window.localStorage.getItem(KEY) ?? "{}";
    if (raw === cachedRaw && cachedStore) return cachedStore;
    cachedRaw = raw;
    cachedStore = parseStore(raw, now);
    return cachedStore;
  } catch {
    return emptyStore();
  }
}

function trim(entries: Record<string, SavedSource>, limit: number): Record<string, SavedSource> {
  return Object.fromEntries(
    Object.entries(entries)
      .sort((a, b) => b[1].updatedAt - a[1].updatedAt)
      .slice(0, limit),
  );
}

function writeStore(store: StreamMemoryStore): void {
  if (typeof window === "undefined") return;
  const next: StreamMemoryStore = {
    titles: trim(store.titles, MAX_TITLES),
    series: trim(store.series, MAX_SERIES),
  };
  try {
    const raw = JSON.stringify(next);
    window.localStorage.setItem(KEY, raw);
    cachedRaw = raw;
    cachedStore = next;
  } catch {
    cachedRaw = null;
    cachedStore = null;
  }
}

/**
 * Remembers the source that actually reached playback for this title/episode
 * and for the series profile used when auto-advancing to another episode.
 */
export function rememberPlayedSource(source: StreamSource, context: StreamMemoryContext): SavedSource | null {
  if (source.demo || source.id.startsWith("torrent-") || typeof window === "undefined") return null;
  const now = Date.now();
  const saved = toSavedSource(source, now);
  const store = readStore(now);
  const next: StreamMemoryStore = { titles: { ...store.titles }, series: { ...store.series } };
  next.titles[titleMemoryKey(context)] = saved;
  const seriesKey = seriesMemoryKey(context);
  if (seriesKey) next.series[seriesKey] = saved;
  writeStore(next);
  return saved;
}

/**
 * Returns the source to prefer for this title: exact episode memory first,
 * then an explicit progress snapshot, then the series profile for a new episode.
 */
export function getPreferredSource(
  context: StreamMemoryContext,
  savedProgressSource?: SavedSource | null,
): SavedSource | null {
  const now = Date.now();
  const store = readStore(now);
  const candidates: SavedSource[] = [];
  const exact = store.titles[titleMemoryKey(context)];
  if (exact) candidates.push(exact);
  if (validSaved(savedProgressSource, now) && savedProgressSource.provider !== "torrent") {
    candidates.push(savedProgressSource);
  }
  const seriesKey = seriesMemoryKey(context);
  if (seriesKey) {
    const series = store.series[seriesKey];
    if (series) candidates.push(series);
  }
  if (candidates.length === 0) return null;
  return candidates.reduce((latest, item) => (item.updatedAt > latest.updatedAt ? item : latest));
}
