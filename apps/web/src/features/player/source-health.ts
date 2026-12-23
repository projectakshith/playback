import type { StreamSource } from "./types";

interface Health { starts: number; failures: number; stalls: number; startupMs: number; updated: number }
type Outcome = "start" | "failure" | "stall";
const KEY = "playback:source-health:v1";
const TTL = 7 * 24 * 60 * 60 * 1000;

function sourceKey(source: StreamSource): string | null {
  if (source.demo || source.id.startsWith("torrent-")) return null;
  return `${source.id.split("-")[0].toLowerCase()}:${source.type}`;
}
function read(): Record<string, Health> {
  if (typeof window === "undefined") return {};
  try {
    const parsed = JSON.parse(window.localStorage.getItem(KEY) ?? "{}") as Record<string, Health>;
    return Object.fromEntries(Object.entries(parsed).filter(([, h]) => h && Number.isFinite(h.updated) && Date.now() - h.updated < TTL));
  } catch { return {}; }
}
export function recordSourceOutcome(source: StreamSource, outcome: Outcome, milliseconds = 0) {
  const key = sourceKey(source); if (!key || typeof window === "undefined") return;
  const all = read();
  const h = all[key] ?? { starts: 0, failures: 0, stalls: 0, startupMs: 0, updated: 0 };
  if (outcome === "start") { h.startupMs = h.starts ? h.startupMs * 0.7 + milliseconds * 0.3 : milliseconds; h.starts++; }
  if (outcome === "failure") h.failures++;
  if (outcome === "stall") h.stalls++;
  h.updated = Date.now(); all[key] = h;
  try { window.localStorage.setItem(KEY, JSON.stringify(Object.fromEntries(Object.entries(all).sort((a,b) => b[1].updated-a[1].updated).slice(0, 64)))); } catch { /* session can continue */ }
}
function score(health?: Health) {
  if (!health) return 0;
  const reliability = (health.starts + 2) / (health.starts + health.failures + 4);
  return (reliability - 0.5) * 8 - Math.min(3, health.stalls / Math.max(1, health.starts)) - Math.min(2, health.startupMs / 4000);
}
export function rankSources(sources: StreamSource[]): StreamSource[] {
  const all = read();
  return sources.map((source, index) => ({ source, index, score: score(all[sourceKey(source) ?? ""]) }))
    .sort((a,b) => b.score - a.score || a.index - b.index).map(({ source }) => source);
}
export function sourceHealthLabel(source: StreamSource): string {
  const health = read()[sourceKey(source) ?? ""];
  if (!health || health.starts + health.failures === 0) return "Untested";
  const latency = health.startupMs > 0 ? `${(health.startupMs / 1000).toFixed(1)}s` : "—";
  const stalls = health.stalls > 0 ? ` · ${health.stalls} stalls` : "";
  return `${Math.round(100 * health.starts / (health.starts + health.failures))}% starts · ${latency}${stalls}`;
}
