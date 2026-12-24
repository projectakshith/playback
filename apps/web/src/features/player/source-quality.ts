import type { StreamSource } from "./types";

export interface NormalizedQuality {
  /** Canonical vertical resolution (2160, 1080, 720, ...), or 0 when unknown. */
  height: number;
  /** Declared bitrate in kbps, or 0 when unknown. */
  bitrateKbps: number;
  /** Stable tier used in memory and health keys ("2160", "1080", "auto"). */
  tier: string;
  /** Human-readable quality such as "1080p" or "Auto". */
  label: string;
}

export interface SourceDescriptor extends NormalizedQuality {
  provider: string;
  type: StreamSource["type"];
  /** Stable identity for this provider lane/quality across responses. */
  profileKey: string;
  /** Provider + type + quality tier; survives lane/index changes across episodes. */
  matchKey: string;
  /** Raw declared quality string, useful for display. */
  declaredQuality: string;
}

/** A compact source reference safe to persist (never contains the signed URL). */
export interface SavedSource {
  provider: string;
  type: StreamSource["type"];
  tier: string;
  profileKey: string;
  matchKey: string;
  label: string;
  quality: string;
  updatedAt: number;
}

/** Maps a raw height to a familiar resolution tier. */
export function canonicalHeight(height: number): number {
  if (!Number.isFinite(height) || height <= 0) return 0;
  if (height >= 2000) return 2160;
  if (height >= 1300) return 1440;
  if (height >= 900) return 1080;
  if (height >= 650) return 720;
  if (height >= 420) return 480;
  if (height >= 300) return 360;
  return 0;
}

function canonicalWidth(width: number): number {
  if (!Number.isFinite(width) || width <= 0) return 0;
  if (width >= 3400) return 2160;
  if (width >= 2300) return 1440;
  if (width >= 1700) return 1080;
  if (width >= 1100) return 720;
  if (width >= 720) return 480;
  if (width >= 600) return 360;
  return 0;
}

/**
 * Maps a frame width/height pair to a familiar resolution tier. Ultra-wide
 * scope masters report e.g. 3840x1600 (4K) or 1920x800 (Full HD); considering
 * both axes keeps those in the right tier instead of underselling them.
 */
export function resolutionHeight(width: number, height: number): number {
  return Math.max(canonicalHeight(height), canonicalWidth(width));
}

function parseHeight(text: string): number {
  const dims = text.match(/(\d{3,4})\s*[x×]\s*(\d{3,4})/i);
  if (dims) {
    return resolutionHeight(Number(dims[1]), Number(dims[2]));
  }
  const p = text.match(/(?:^|[^0-9])(\d{3,4})p\b/i);
  if (p) return canonicalHeight(Number(p[1]));
  if (/\b4k\b|\buhd\b|\bultra\s*hd\b/i.test(text)) return 2160;
  if (/\b2k\b|\bqhd\b/i.test(text)) return 1440;
  if (/\bfull\s*hd\b|\bfhd\b|\bfullhd\b/i.test(text)) return 1080;
  if (/\bhd\b/i.test(text)) return 720;
  if (/\bsd\b/i.test(text)) return 480;
  return 0;
}

function parseBitrateKbps(text: string): number {
  const mbps = text.match(/(\d+(?:\.\d+)?)\s*mbps\b/i);
  if (mbps) return Math.round(Number(mbps[1]) * 1000);
  const kbps = text.match(/(\d{2,6})\s*kbps\b/i);
  if (kbps) return Number(kbps[1]);
  return 0;
}

export function parseQuality(source: Pick<StreamSource, "quality" | "label">): NormalizedQuality {
  const raw = (source.quality ?? "").trim();
  let height = parseHeight(raw);
  let bitrateKbps = parseBitrateKbps(raw);
  if (height === 0) height = parseHeight(source.label ?? "");
  if (bitrateKbps === 0) bitrateKbps = parseBitrateKbps(source.label ?? "");
  return {
    height,
    bitrateKbps,
    tier: height > 0 ? String(height) : "auto",
    label: height > 0 ? `${height}p` : "Auto",
  };
}

function slug(value: string): string {
  return value.toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-+|-+$/g, "");
}

function laneVariant(source: StreamSource, provider: string, rest: string): string {
  // Most adapters use ids like "<provider>-<lane>-<index>" or
  // "<provider>-<index>". Sanitized upstream hashes (Punkflix) are unique per
  // title, so prefer the human lane in the label for those.
  if (rest && rest.length <= 18) return rest.toLowerCase();
  const label = (source.label ?? "").split("·").slice(1).join("·").split("(")[0] ?? "";
  const fromLabel = slug(label).slice(0, 40);
  if (fromLabel) return fromLabel;
  if (rest) return rest.slice(0, 12).toLowerCase();
  return `${provider}-default`;
}

export function describeSource(source: StreamSource): SourceDescriptor {
  const provider = source.id.split("-")[0]?.toLowerCase() || "unknown";
  const rest = source.id.startsWith(`${provider}-`) ? source.id.slice(provider.length + 1) : "";
  const quality = parseQuality(source);
  const variant = laneVariant(source, provider, rest);
  return {
    ...quality,
    provider,
    type: source.type,
    profileKey: `${provider}:${source.type}:${quality.tier}:${variant}`,
    matchKey: `${provider}:${source.type}:${quality.tier}`,
    declaredQuality: (source.quality ?? "").trim(),
  };
}

export function providerKey(source: StreamSource): string {
  return `${describeSource(source).provider}:${source.type}`;
}

export function toSavedSource(source: StreamSource, updatedAt = Date.now()): SavedSource {
  const descriptor = describeSource(source);
  return {
    provider: descriptor.provider,
    type: descriptor.type,
    tier: descriptor.tier,
    profileKey: descriptor.profileKey,
    matchKey: descriptor.matchKey,
    label: source.label,
    quality: descriptor.declaredQuality,
    updatedAt,
  };
}

/**
 * How strongly a source matches a remembered one: 3 = same lane/profile,
 * 2 = same provider and quality tier, 1 = same provider, 0 = unrelated.
 */
export function preferenceRank(source: StreamSource, preferred?: SavedSource | null): number {
  if (!preferred) return 0;
  const descriptor = describeSource(source);
  if (descriptor.provider !== preferred.provider || descriptor.type !== preferred.type) return 0;
  if (descriptor.profileKey === preferred.profileKey) return 3;
  if (descriptor.tier === preferred.tier) return 2;
  return 1;
}
