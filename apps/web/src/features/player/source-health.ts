import type { StreamSource } from "./types";
import {
  canonicalHeight,
  describeSource,
  preferenceRank,
  type SavedSource,
  type SourceDescriptor,
} from "./source-quality";

interface HealthCounters {
  starts: number;
  failures: number;
  stalls: number;
  startupMs: number;
  consecutiveFailures: number;
  cooldownUntil: number;
  observedHeight?: number;
  observedBitrateKbps?: number;
  updated: number;
}

interface HealthStore {
  providers: Record<string, HealthCounters>;
  sources: Record<string, HealthCounters>;
}

export interface SourceProbe {
  ok: boolean;
  at: number;
  /** Time until the selected media playlist (or MP4 range) was ready. */
  latencyMs: number;
  /** Highest resolution advertised by the source ladder. */
  maxHeight: number;
  maxBitrateKbps: number;
  /** Rung selected for the current network cap. */
  testedHeight: number;
  testedBitrateKbps: number;
  firstSegmentUrl?: string;
  initSegmentUrl?: string;
  error?: string;
}

export type SourceOutcome = "start" | "failure" | "stall";

export interface OutcomeOptions {
  /** Startup latency for "start", or buffered waiting time for "stall". */
  milliseconds?: number;
}

export interface RankOptions {
  /** Highest resolution this network/user setting can sustain. */
  capHeight?: number;
  preferred?: SavedSource | null;
  excludedIds?: ReadonlySet<string>;
  now?: number;
}

const KEY = "playback:source-health:v2";
export const SOURCE_HEALTH_EVENT = "playback:source-health-change";
const TTL_MS = 7 * 24 * 60 * 60 * 1000;
const PROBE_TTL_MS = 10 * 60 * 1000;
const MAX_SOURCES = 160;
const MAX_PROVIDERS = 64;
const BASE_COOLDOWN_MS = 10 * 60 * 1000;
const MAX_COOLDOWN_MS = 6 * 60 * 60 * 1000;

const probeCache = new Map<string, SourceProbe>();
let cachedRaw: string | null = null;
let cachedStore: HealthStore | null = null;

function emptyStore(): HealthStore {
  return { providers: {}, sources: {} };
}

function emptyCounters(now = 0): HealthCounters {
  return { starts: 0, failures: 0, stalls: 0, startupMs: 0, consecutiveFailures: 0, cooldownUntil: 0, updated: now };
}

function validCounters(value: unknown): value is HealthCounters {
  if (!value || typeof value !== "object") return false;
  const entry = value as Partial<HealthCounters>;
  return (
    typeof entry.starts === "number" &&
    typeof entry.failures === "number" &&
    typeof entry.stalls === "number" &&
    typeof entry.updated === "number"
  );
}

function normalizeCounters(entry: HealthCounters): HealthCounters {
  return {
    starts: Number.isFinite(entry.starts) ? entry.starts : 0,
    failures: Number.isFinite(entry.failures) ? entry.failures : 0,
    stalls: Number.isFinite(entry.stalls) ? entry.stalls : 0,
    startupMs: Number.isFinite(entry.startupMs) ? entry.startupMs : 0,
    consecutiveFailures: Number.isFinite(entry.consecutiveFailures) ? entry.consecutiveFailures : 0,
    cooldownUntil: Number.isFinite(entry.cooldownUntil) ? entry.cooldownUntil : 0,
    observedHeight: Number.isFinite(entry.observedHeight) ? entry.observedHeight : undefined,
    observedBitrateKbps: Number.isFinite(entry.observedBitrateKbps) ? entry.observedBitrateKbps : undefined,
    updated: entry.updated,
  };
}

function parseStore(raw: string, now: number): HealthStore {
  try {
    const parsed = JSON.parse(raw) as Partial<HealthStore>;
    const keep = (entries: unknown): Record<string, HealthCounters> => {
      if (!entries || typeof entries !== "object") return {};
      const out: Record<string, HealthCounters> = {};
      for (const [key, value] of Object.entries(entries)) {
        if (!validCounters(value)) continue;
        if (now - value.updated >= TTL_MS) continue;
        out[key] = normalizeCounters(value);
      }
      return out;
    };
    return { providers: keep(parsed.providers), sources: keep(parsed.sources) };
  } catch {
    return emptyStore();
  }
}

function readStore(now = Date.now()): HealthStore {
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

function prune(store: HealthStore, now: number): HealthStore {
  const trim = (entries: Record<string, HealthCounters>, limit: number) => {
    const items = Object.entries(entries)
      .filter(([, entry]) => now - entry.updated < TTL_MS)
      .sort((a, b) => b[1].updated - a[1].updated)
      .slice(0, limit);
    return Object.fromEntries(items);
  };
  return { providers: trim(store.providers, MAX_PROVIDERS), sources: trim(store.sources, MAX_SOURCES) };
}

function emitHealthChange(): void {
  if (typeof window === "undefined") return;
  window.dispatchEvent(new Event(SOURCE_HEALTH_EVENT));
}

function writeStore(store: HealthStore, now = Date.now()): void {
  if (typeof window === "undefined") return;
  const next = prune(store, now);
  try {
    const raw = JSON.stringify(next);
    window.localStorage.setItem(KEY, raw);
    cachedRaw = raw;
    cachedStore = next;
  } catch {
    // Playback can continue when storage is unavailable.
    cachedRaw = null;
    cachedStore = null;
  }
  emitHealthChange();
}

/** Fades old evidence so recent playback behaviour dominates the score. */
function decayed(entry: HealthCounters | undefined, now: number): HealthCounters | undefined {
  if (!entry) return undefined;
  const age = Math.max(0, now - entry.updated);
  if (age >= TTL_MS) return undefined;
  const factor = Math.pow(0.5, age / TTL_MS);
  return {
    ...entry,
    starts: entry.starts * factor,
    failures: entry.failures * factor,
    stalls: entry.stalls * factor,
  };
}

function providerStorageKey(descriptor: SourceDescriptor): string {
  return `${descriptor.provider}:${descriptor.type}`;
}

function updateCounters(entry: HealthCounters, outcome: SourceOutcome, options: OutcomeOptions, now: number): HealthCounters {
  const next = { ...entry, updated: now };
  if (outcome === "start") {
    const latency = Math.max(0, options.milliseconds ?? 0);
    next.startupMs = entry.starts > 0 && entry.startupMs > 0 ? entry.startupMs * 0.7 + latency * 0.3 : latency;
    next.starts += 1;
    next.consecutiveFailures = 0;
    next.cooldownUntil = 0;
  } else if (outcome === "failure") {
    next.failures += 1;
    next.consecutiveFailures = entry.consecutiveFailures + 1;
    const exponent = Math.min(5, Math.max(0, next.consecutiveFailures - 1));
    next.cooldownUntil = now + Math.min(MAX_COOLDOWN_MS, BASE_COOLDOWN_MS * 2 ** exponent);
  } else {
    next.stalls += 1;
  }
  return next;
}

/**
 * Records a real playback observation for both the source profile and its
 * provider. Provider stats act as a prior for sources without direct history.
 */
export function recordSourceOutcome(source: StreamSource, outcome: SourceOutcome, options: OutcomeOptions = {}): void {
  if (source.demo || source.id.startsWith("torrent-") || typeof window === "undefined") return;
  const now = Date.now();
  const raw = readStore(now);
  const store: HealthStore = {
    providers: { ...raw.providers },
    sources: { ...raw.sources },
  };
  const descriptor = describeSource(source);
  const pKey = providerStorageKey(descriptor);
  const pEntry = decayed(store.providers[pKey], now) ?? emptyCounters(now);
  const sEntry = decayed(store.sources[descriptor.profileKey], now) ?? emptyCounters(now);

  const nextProvider = updateCounters(pEntry, outcome, options, now);
  const nextSource = updateCounters(sEntry, outcome, options, now);
  if (outcome === "failure") {
    // Cooldown is per source lane, so a sibling rendition from the same
    // provider stays available.
    nextProvider.cooldownUntil = 0;
  }
  store.providers[pKey] = nextProvider;
  store.sources[descriptor.profileKey] = nextSource;
  writeStore(store, now);
}

/** Clears the cooldown when the user explicitly retries a source. */
export function clearSourceCooldown(source: StreamSource): void {
  if (typeof window === "undefined") return;
  const now = Date.now();
  const raw = readStore(now);
  const descriptor = describeSource(source);
  const entry = raw.sources[descriptor.profileKey];
  if (!entry || entry.cooldownUntil <= now) return;
  const store: HealthStore = { providers: { ...raw.providers }, sources: { ...raw.sources } };
  store.sources[descriptor.profileKey] = { ...entry, cooldownUntil: 0, updated: now };
  writeStore(store, now);
}

function probeLookup(source: StreamSource, now: number): SourceProbe | null {
  const probe = probeCache.get(source.url);
  if (!probe) return null;
  if (now - probe.at >= PROBE_TTL_MS) {
    probeCache.delete(source.url);
    return null;
  }
  return probe;
}

export function getSourceProbe(source: StreamSource, now = Date.now()): SourceProbe | null {
  if (source.demo || source.id.startsWith("torrent-")) return null;
  return probeLookup(source, now);
}

/** Stores the observed HLS ladder (or declared MP4 rung) for a source profile. */
export function recordObservedLadder(source: StreamSource, maxHeight: number, maxBitrateKbps: number): void {
  if (source.demo || source.id.startsWith("torrent-") || typeof window === "undefined") return;
  const height = canonicalHeight(maxHeight);
  if (height <= 0) return;
  const now = Date.now();
  const raw = readStore(now);
  const descriptor = describeSource(source);
  const store: HealthStore = { providers: { ...raw.providers }, sources: { ...raw.sources } };
  const entry = decayed(store.sources[descriptor.profileKey], now) ?? emptyCounters(now);
  store.sources[descriptor.profileKey] = {
    ...entry,
    observedHeight: Math.max(height, canonicalHeight(entry.observedHeight ?? 0)),
    observedBitrateKbps: Math.max(Math.round(maxBitrateKbps), entry.observedBitrateKbps ?? 0),
    updated: now,
  };
  writeStore(store, now);
}

/** Stores the result of a non-blocking background source check. */
export function recordSourceProbe(source: StreamSource, probe: SourceProbe): void {
  if (source.demo || source.id.startsWith("torrent-") || typeof window === "undefined") return;
  probeCache.set(source.url, probe);
  if (probe.ok && probe.maxHeight > 0) recordObservedLadder(source, probe.maxHeight, probe.maxBitrateKbps);
  emitHealthChange();
}

function effectiveCooldownUntil(entry: HealthCounters | undefined, now: number): number {
  if (!entry || !Number.isFinite(entry.cooldownUntil) || entry.cooldownUntil <= now) return 0;
  return entry.cooldownUntil;
}

export function isSourceCooling(source: StreamSource, now = Date.now()): boolean {
  const entry = decayed(readStore(now).sources[describeSource(source).profileKey], now);
  return effectiveCooldownUntil(entry, now) > now;
}

function reliability(
  sourceEntry: HealthCounters | undefined,
  providerEntry: HealthCounters | undefined,
  probe: SourceProbe | null,
): number {
  const pStarts = providerEntry?.starts ?? 0;
  const pFailures = providerEntry?.failures ?? 0;
  const pStalls = providerEntry?.stalls ?? 0;
  const priorRate = (pStarts + 2) / (pStarts + pFailures + 4);
  const starts = sourceEntry?.starts ?? 0;
  const failures = sourceEntry?.failures ?? 0;
  const stalls = sourceEntry?.stalls ?? 0;
  const startRate = (starts + 4 * priorRate) / (starts + failures + 4);
  const priorStallRate = pStalls / (pStarts + pFailures + 2);
  const stallRatio = (stalls + 4 * priorStallRate) / (starts + failures + 4);
  const startupPenalty = starts > 0 ? Math.min(0.12, (sourceEntry?.startupMs ?? 0) / 15000 * 0.12) : 0;
  let value = startRate - Math.min(0.35, stallRatio * 0.6) - startupPenalty;
  if (probe?.ok && probe.latencyMs > 4000) {
    value -= Math.min(0.08, (probe.latencyMs - 4000) / 30000);
  }
  return Math.max(0.05, Math.min(1, value));
}

interface EvaluatedSource {
  source: StreamSource;
  descriptor: SourceDescriptor;
  index: number;
  reachHeight: number;
  /** Highest rung the source advertises, used as a quality tiebreak at HD+ caps. */
  headroomHeight: number;
  bitrateKbps: number;
  reliability: number;
  preference: number;
  latencyMs: number;
  probeFailed: boolean;
  cooling: boolean;
  excluded: boolean;
  negativeEvidence: boolean;
}

function evaluateSource(
  source: StreamSource,
  index: number,
  store: HealthStore,
  options: Required<Pick<RankOptions, "now">> & RankOptions,
): EvaluatedSource {
  const now = options.now;
  const descriptor = describeSource(source);
  const probe = probeLookup(source, now);
  const provider = decayed(store.providers[providerStorageKey(descriptor)], now);
  const sourceEntry = decayed(store.sources[descriptor.profileKey], now);
  const observedHeight = canonicalHeight(sourceEntry?.observedHeight ?? 0);
  const probedHeight = probe?.ok ? canonicalHeight(probe.maxHeight) : 0;
  const declaredHeight = canonicalHeight(descriptor.height);
  const maxHeight = probedHeight || observedHeight || declaredHeight;
  const cap = canonicalHeight(options.capHeight ?? 0);
  const reachHeight = maxHeight > 0 ? (cap > 0 ? Math.min(maxHeight, cap) : maxHeight) : 0;

  let bitrateKbps = descriptor.bitrateKbps;
  if (probe?.ok) {
    const tested = probe.testedHeight > 0 ? canonicalHeight(probe.testedHeight) : 0;
    if (tested > 0 && reachHeight > 0 && tested === reachHeight) {
      bitrateKbps = probe.testedBitrateKbps || probe.maxBitrateKbps;
    } else if (reachHeight > 0 && maxHeight > 0 && reachHeight === maxHeight) {
      bitrateKbps = probe.maxBitrateKbps || bitrateKbps;
    } else {
      bitrateKbps = 0;
    }
  } else if (maxHeight > 0 && reachHeight > 0 && reachHeight < maxHeight) {
    // Declared bitrate belongs to a higher rung than the cap; don't let it
    // break ties at the lower reachable resolution.
    bitrateKbps = 0;
  }

  const cooldownUntil = effectiveCooldownUntil(sourceEntry, now);
  const negativeEvidence =
    (sourceEntry?.failures ?? 0) +
      (sourceEntry?.stalls ?? 0) +
      (provider?.failures ?? 0) +
      (provider?.stalls ?? 0) >
    0.01;
  return {
    source,
    descriptor,
    index,
    reachHeight,
    // At HD caps and above, a source with a higher rung (e.g. a 4K/scope
    // ladder playing its Full HD rung under Auto) is a better pick than a
    // source whose ladder tops out at the cap. Below HD, prefer sources that
    // actually fit the small cap instead.
    headroomHeight: reachHeight >= 1080 ? maxHeight : 0,
    bitrateKbps,
    reliability: reliability(sourceEntry, provider, probe),
    preference: preferenceRank(source, options.preferred ?? null),
    latencyMs: probe?.ok ? probe.latencyMs : (sourceEntry?.starts ?? 0) > 0 ? sourceEntry!.startupMs : 1500,
    probeFailed: Boolean(probe && !probe.ok),
    cooling: cooldownUntil > now,
    excluded: Boolean(options.excludedIds?.has(source.id)),
    negativeEvidence,
  };
}

function preferenceOrder(a: EvaluatedSource, b: EvaluatedSource): number {
  return (
    b.reachHeight - a.reachHeight ||
    b.headroomHeight - a.headroomHeight ||
    b.bitrateKbps - a.bitrateKbps ||
    b.preference - a.preference ||
    b.reliability - a.reliability ||
    a.latencyMs - b.latencyMs ||
    a.index - b.index
  );
}

/**
 * Quality-first, reliability-gated ordering. High resolution is preferred when
 * a source is healthy enough to sustain it; unstable or cooling sources drop
 * out of the eligible pool instead of being retried on every lookup.
 */
export function rankSources(sources: StreamSource[], options: RankOptions = {}): StreamSource[] {
  if (sources.length <= 1) return [...sources];
  const now = options.now ?? Date.now();
  const store = readStore(now);
  const evaluated = sources.map((source, index) => evaluateSource(source, index, store, { ...options, now }));

  const primary = evaluated.filter((entry) => !entry.excluded && !entry.cooling);
  if (primary.length === 0) {
    return evaluated
      .sort((a, b) => Number(a.excluded) - Number(b.excluded) || Number(a.cooling) - Number(b.cooling) || preferenceOrder(a, b))
      .map((entry) => entry.source);
  }

  const clean = primary.filter((entry) => !entry.probeFailed);
  const pool = clean.length > 0 ? clean : primary;
  const bestReliability = pool.reduce((best, entry) => Math.max(best, entry.reliability), 0);
  // Reliability has veto power for sources with negative evidence: a source
  // that has actually failed/stalled far more than the best option is skipped
  // even if it advertises more resolution. Untested-but-clean high-res sources
  // are not vetoed merely because a lower-res source has a lucky short record.
  const gate = Math.max(0.05, bestReliability * 0.75);
  const eligible = pool.filter((entry) => entry.reliability >= gate || !entry.negativeEvidence);
  const chosen = eligible.length > 0 ? eligible : pool;
  const chosenSet = new Set(chosen.map((entry) => entry.source.id));
  const orderedEligible = [...chosen].sort(preferenceOrder);
  const rest = evaluated
    .filter((entry) => !chosenSet.has(entry.source.id))
    .sort((a, b) => Number(a.excluded) - Number(b.excluded) || Number(a.cooling) - Number(b.cooling) || preferenceOrder(a, b));
  return [...orderedEligible, ...rest].map((entry) => entry.source);
}

function formatLatency(milliseconds: number): string {
  if (!Number.isFinite(milliseconds) || milliseconds <= 0) return "0.0s";
  return `${(milliseconds / 1000).toFixed(milliseconds >= 10000 ? 0 : 1)}s`;
}

export function sourceHealthLabel(source: StreamSource): string {
  if (source.demo || source.id.startsWith("torrent-")) return "Local torrent";
  const now = Date.now();
  const store = readStore(now);
  const descriptor = describeSource(source);
  const entry = decayed(store.sources[descriptor.profileKey], now);
  const cooldownUntil = effectiveCooldownUntil(entry, now);
  if (cooldownUntil > now) {
    const minutes = Math.max(1, Math.ceil((cooldownUntil - now) / 60000));
    return `Cooling ${minutes}m`;
  }
  const probe = probeLookup(source, now);
  if (probe?.ok) {
    const resolution = probe.testedHeight > 0 ? ` · ${probe.testedHeight}p` : "";
    return `Ready ${formatLatency(probe.latencyMs)}${resolution}`;
  }
  if (probe && !probe.ok) return "Check failed";
  if (!entry || entry.starts + entry.failures < 0.5) return "Untested";
  const success = Math.round(100 * entry.starts / (entry.starts + entry.failures));
  const latency = entry.startupMs > 0 ? ` · ${formatLatency(entry.startupMs)}` : "";
  const stalls = entry.stalls >= 1 ? ` · ${Math.round(entry.stalls)} stall${Math.round(entry.stalls) === 1 ? "" : "s"}` : "";
  return `${success}% starts${latency}${stalls}`;
}
