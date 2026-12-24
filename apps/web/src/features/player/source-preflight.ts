import type { PlaybackPlan, StreamSource } from "./types";
import {
  getConnection,
  readStoredNetworkMode,
  resolveNetworkProfile,
  type NetworkProfile,
} from "./bandwidth";
import {
  getSourceProbe,
  rankSources,
  recordSourceProbe,
  type SourceProbe,
} from "./source-health";
import { canonicalHeight, describeSource, resolutionHeight } from "./source-quality";
import { getPreferredSource } from "./stream-memory";
import type { PrefetchTarget } from "./playback-cache";

const MANIFEST_TIMEOUT_MS = 5000;
const PLAYLIST_TIMEOUT_MS = 6000;
const MP4_PROBE_BYTES = 1_572_864;
const PROBE_TTL_MS = 10 * 60 * 1000;
const PREFLIGHT_RERUN_MS = 2 * 60 * 1000;
const WARMED_LIMIT = 256;

interface Variant {
  url: string;
  bandwidth: number;
  height: number;
}

const inFlightProbes = new Map<string, Promise<SourceProbe>>();
const lastPreflightAt = new Map<string, number>();
const warmedUrls = new Set<string>();

function canPrefetch(): boolean {
  if (typeof window === "undefined" || typeof navigator === "undefined") return false;
  const conn = (navigator as Navigator & {
    connection?: { saveData?: boolean; effectiveType?: string };
  }).connection;
  if (!conn) return true;
  if (conn.saveData) return false;
  if (conn.effectiveType === "slow-2g" || conn.effectiveType === "2g") return false;
  return true;
}

function currentProfile(): NetworkProfile {
  return resolveNetworkProfile(readStoredNetworkMode(), getConnection());
}

function targetKey(target: PrefetchTarget): string {
  return `${target.id}:${target.season ?? 1}:${target.episode ?? 1}`;
}

function memoryContext(target: PrefetchTarget) {
  return {
    id: target.id,
    isSeries: Boolean(target.isSeries),
    season: target.season ?? 1,
    episode: target.episode ?? 1,
  };
}

async function fetchText(url: string, timeoutMs: number): Promise<{ text: string; endedAt: number }> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), timeoutMs);
  try {
    const res = await fetch(url, {
      mode: "cors",
      credentials: "omit",
      cache: "default",
      signal: controller.signal,
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const text = await res.text();
    return { text, endedAt: performance.now() };
  } finally {
    window.clearTimeout(timer);
  }
}

function parseAttributes(line: string): Record<string, string> {
  const out: Record<string, string> = {};
  const body = line.includes(":") ? line.slice(line.indexOf(":") + 1) : "";
  const pattern = /([A-Z0-9-]+)=("[^"]*"|[^,]*)/g;
  let match: RegExpExecArray | null;
  while ((match = pattern.exec(body))) {
    out[match[1]] = match[2].replace(/^"|"$/g, "");
  }
  return out;
}

function parseVariants(text: string, baseUrl: string): Variant[] {
  const lines = text.split(/\r?\n/).map((line) => line.trim());
  const variants: Variant[] = [];
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i];
    if (!line.startsWith("#EXT-X-STREAM-INF:")) continue;
    const attrs = parseAttributes(line);
    let uri = "";
    for (let j = i + 1; j < lines.length; j += 1) {
      if (!lines[j] || lines[j].startsWith("#")) continue;
      uri = lines[j];
      break;
    }
    if (!uri) continue;
    const resolution = (attrs.RESOLUTION ?? "").match(/^(\d+)\s*x\s*(\d+)$/i);
    const height = resolution ? resolutionHeight(Number(resolution[1]), Number(resolution[2])) : 0;
    // hls.js reports/uses BANDWIDTH (peak advertised); prefer it over average
    // so probe evidence matches the player's own ladder reporting.
    const bandwidth = Number(attrs.BANDWIDTH || attrs["AVERAGE-BANDWIDTH"] || 0);
    try {
      variants.push({ url: new URL(uri, baseUrl).toString(), bandwidth, height });
    } catch {
      // Ignore malformed lines in an otherwise valid manifest.
    }
  }
  return variants;
}

function parseMediaPlaylist(text: string, baseUrl: string): { firstSegmentUrl?: string; initSegmentUrl?: string } {
  const lines = text.split(/\r?\n/).map((line) => line.trim());
  let initSegmentUrl: string | undefined;
  let firstSegmentUrl: string | undefined;
  for (const line of lines) {
    if (!initSegmentUrl && line.startsWith("#EXT-X-MAP:")) {
      const match = line.match(/URI="([^"]+)"/);
      if (match?.[1]) {
        try { initSegmentUrl = new URL(match[1], baseUrl).toString(); } catch { /* ignore */ }
      }
    }
    if (!firstSegmentUrl && line && !line.startsWith("#")) {
      try { firstSegmentUrl = new URL(line, baseUrl).toString(); } catch { /* ignore */ }
    }
    if (initSegmentUrl && firstSegmentUrl) break;
  }
  return { firstSegmentUrl, initSegmentUrl };
}

function failedProbe(startedAt: number, error: unknown): SourceProbe {
  const message = error instanceof Error ? (error.name === "AbortError" ? "timeout" : error.message) : "check failed";
  return {
    ok: false,
    at: Date.now(),
    latencyMs: Math.round(performance.now() - startedAt),
    maxHeight: 0,
    maxBitrateKbps: 0,
    testedHeight: 0,
    testedBitrateKbps: 0,
    error: message,
  };
}

async function probeHls(source: StreamSource, startedAt: number): Promise<SourceProbe> {
  const first = await fetchText(source.url, MANIFEST_TIMEOUT_MS);
  const variants = parseVariants(first.text, source.url);
  const descriptor = describeSource(source);
  if (variants.length === 0) {
    if (!first.text.includes("#EXTM3U") || !first.text.includes("#EXTINF")) {
      throw new Error("not a media playlist");
    }
    const media = parseMediaPlaylist(first.text, source.url);
    return {
      ok: true,
      at: Date.now(),
      latencyMs: Math.round(first.endedAt - startedAt),
      maxHeight: descriptor.height,
      maxBitrateKbps: descriptor.bitrateKbps,
      testedHeight: descriptor.height,
      testedBitrateKbps: descriptor.bitrateKbps,
      firstSegmentUrl: media.firstSegmentUrl,
      initSegmentUrl: media.initSegmentUrl,
    };
  }

  const cap = currentProfile().maxHeight;
  const withHeight = variants.filter((variant) => variant.height > 0);
  const withinCap = withHeight.filter((variant) => variant.height <= cap);
  const chosen =
    withinCap.sort((a, b) => b.height - a.height || b.bandwidth - a.bandwidth)[0] ??
    withHeight.sort((a, b) => a.height - b.height || b.bandwidth - a.bandwidth)[0] ??
    [...variants].sort((a, b) => b.bandwidth - a.bandwidth)[0];
  const second = await fetchText(chosen.url, PLAYLIST_TIMEOUT_MS);
  if (!second.text.includes("#EXTM3U") || !second.text.includes("#EXTINF")) {
    throw new Error("variant is not a media playlist");
  }
  const media = parseMediaPlaylist(second.text, chosen.url);
  const maxHeight = withHeight.reduce((max, variant) => Math.max(max, variant.height), 0) || descriptor.height;
  const maxBitrateKbps = Math.round(variants.reduce((max, variant) => Math.max(max, variant.bandwidth), 0) / 1000);
  return {
    ok: true,
    at: Date.now(),
    latencyMs: Math.round(second.endedAt - startedAt),
    maxHeight,
    maxBitrateKbps,
    testedHeight: chosen.height || descriptor.height,
    testedBitrateKbps: Math.round(chosen.bandwidth / 1000) || descriptor.bitrateKbps,
    firstSegmentUrl: media.firstSegmentUrl,
    initSegmentUrl: media.initSegmentUrl,
  };
}

async function probeMp4(source: StreamSource, startedAt: number): Promise<SourceProbe> {
  const controller = new AbortController();
  const timer = window.setTimeout(() => controller.abort(), MANIFEST_TIMEOUT_MS);
  try {
    const res = await fetch(source.url, {
      mode: "cors",
      credentials: "omit",
      headers: { Range: `bytes=0-${MP4_PROBE_BYTES - 1}` },
      signal: controller.signal,
    });
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    const headersAt = performance.now();
    const reader = res.body?.getReader();
    if (reader) {
      let received = 0;
      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        received += value?.byteLength ?? 0;
        if (received >= MP4_PROBE_BYTES) {
          await reader.cancel().catch(() => {});
          break;
        }
      }
    }
    const descriptor = describeSource(source);
    return {
      ok: true,
      at: Date.now(),
      latencyMs: Math.round(headersAt - startedAt),
      maxHeight: descriptor.height,
      maxBitrateKbps: descriptor.bitrateKbps,
      testedHeight: descriptor.height,
      testedBitrateKbps: descriptor.bitrateKbps,
    };
  } finally {
    window.clearTimeout(timer);
  }
}

async function probeSource(source: StreamSource): Promise<SourceProbe> {
  const existing = getSourceProbe(source);
  if (existing && Date.now() - existing.at < PROBE_TTL_MS) return existing;
  const prior = inFlightProbes.get(source.url);
  if (prior) return prior;

  const startedAt = performance.now();
  const work = (async (): Promise<SourceProbe> => {
    try {
      if (source.type === "mp4") return await probeMp4(source, startedAt);
      return await probeHls(source, startedAt);
    } catch (error) {
      return failedProbe(startedAt, error);
    }
  })();

  inFlightProbes.set(source.url, work);
  try {
    const probe = await work;
    recordSourceProbe(source, probe);
    return probe;
  } finally {
    inFlightProbes.delete(source.url);
  }
}

function warmUrl(url: string | undefined, range?: string): void {
  if (!url || warmedUrls.has(url) || warmedUrls.size >= WARMED_LIMIT) return;
  warmedUrls.add(url);
  const headers: HeadersInit = range ? { Range: range } : {};
  void fetch(url, { mode: "cors", credentials: "omit", headers }).catch(() => {});
}

/** Warms only the first bytes needed to render the opening frame of the chosen source. */
function warmSelectedSource(source: StreamSource, probe: SourceProbe | null, profile: NetworkProfile): void {
  if (profile.lowBandwidth) return;
  if (source.type === "mp4") {
    warmUrl(source.url, "bytes=0-1572863");
    return;
  }
  if (!probe?.ok) return;
  warmUrl(probe.initSegmentUrl);
  // hls.js requests the full first segment; preloading it into the HTTP cache
  // removes the manifest -> first-frame round trip when the user clicks Play.
  warmUrl(probe.firstSegmentUrl);
}

function pickProbeCandidates(sources: StreamSource[], limit: number): StreamSource[] {
  const picked: StreamSource[] = [];
  const perProvider = new Map<string, number>();
  for (const source of sources) {
    if (picked.length >= limit) break;
    if (source.demo || source.live || source.id.startsWith("torrent-")) continue;
    if (!/^https?:/i.test(source.url)) continue;
    const provider = describeSource(source).provider;
    const count = perProvider.get(provider) ?? 0;
    if (count >= 2) continue;
    perProvider.set(provider, count + 1);
    picked.push(source);
  }
  return picked;
}

/**
 * Checks candidate manifests and warms the most promising source while the
 * user is still on the title page (or immediately after a direct watch-page
 * plan resolves). It is fire-and-forget; playback never waits on it.
 */
export async function schedulePlaybackPreflight(plan: PlaybackPlan, target: PrefetchTarget): Promise<void> {
  if (!canPrefetch() || plan.mode === "unavailable" || plan.sources.length === 0) return;
  const key = targetKey(target);
  const now = Date.now();
  const last = lastPreflightAt.get(key) ?? 0;
  if (now - last < PREFLIGHT_RERUN_MS) return;
  lastPreflightAt.set(key, now);

  const profile = currentProfile();
  const capHeight = profile.maxHeight;
  const preferred = getPreferredSource(memoryContext(target));
  const ranked = rankSources(plan.sources, { capHeight, preferred });
  const limit = profile.lowBandwidth ? 2 : capHeight <= 720 ? 3 : 6;
  const candidates = pickProbeCandidates(ranked, limit);
  if (candidates.length === 0) return;

  let cursor = 0;
  let warmed = false;
  const concurrency = Math.min(profile.lowBandwidth ? 1 : 3, candidates.length);

  const worker = async () => {
    for (;;) {
      const index = cursor;
      cursor += 1;
      if (index >= candidates.length) return;
      const source = candidates[index];
      const probe = await probeSource(source);
      if (warmed || !probe.ok) continue;

      // Only warm once a completed probe makes a source rank first. This keeps
      // speculative media downloads to one source, even when manifests fail.
      const updated = rankSources(plan.sources, { capHeight, preferred });
      const top = updated.find((item) => !item.demo && !item.live && !item.id.startsWith("torrent-"));
      if (!top) continue;
      const topProbe = getSourceProbe(top);
      if (topProbe?.ok) {
        warmed = true;
        warmSelectedSource(top, topProbe, profile);
      }
    }
  };

  await Promise.all(Array.from({ length: concurrency }, () => worker()));
}
