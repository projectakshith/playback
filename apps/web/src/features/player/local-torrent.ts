"use client";

import { getApiBase } from "@/features/catalog/api";

const TORRENTD_URL_KEY = "playback.torrentdUrl";
const TORRENTD_TOKEN_KEY = "playback.torrentdToken";
export const DEFAULT_TORRENTD_URL = "http://127.0.0.1:9091";

// Public BitTorrent trackers used when an indexer (Comet) doesn't provide its
// own tracker list. Trackers from Torrentio/Comet are merged in first.
export const DEFAULT_TORRENT_TRACKERS = [
  "udp://tracker.opentrackr.org:1337/announce",
  "udp://open.stealth.si:80/announce",
  "udp://tracker.torrent.eu.org:451/announce",
  "udp://exodus.desync.com:6969/announce",
  "udp://tracker.openbittorrent.com:6969/announce",
  "udp://open.demonii.com:1337/announce",
  "wss://tracker.openwebtorrent.com",
  "wss://tracker.webtorrent.dev",
];

export interface TorrentdHealth {
  ok: boolean;
  version: string;
  interface?: string;
  vpnBound: boolean;
  activeTorrents: number;
}

export interface TorrentFile {
  index: number;
  name: string;
  length: number;
  isVideo: boolean;
}

export interface TorrentStatus {
  progress: number;
  bytesCompleted: number;
  totalBytes: number;
  downloadRate: number;
  uploadRate: number;
  peers: number;
  seeds: number;
  state: "streaming" | "metadata" | "complete" | "error" | string;
}

export interface TorrentSession {
  id: string;
  infoHash: string;
  name: string;
  files: TorrentFile[];
  selectedFile: number;
  status: TorrentStatus;
}

export interface RemuxInfo {
  id: string;
  torrentId: string;
  fileIdx: number;
  url: string;
  startSeconds: number;
  retainedStart: number;
  generatedEnd: number;
  finished: boolean;
  bytes: number;
}

export interface OpenTorrentInput {
  magnet?: string;
  infohash?: string;
  fileIdx?: number;
  title?: string;
  trackers?: string[];
}

export interface TorrentRelease {
  infoHash: string;
  fileIdx: number;
  filename: string;
  trackers?: string[];
  indexer: string;
  resolution: number;
  sizeGb?: number;
  seeders?: number;
  remux: boolean;
  bluray: boolean;
  webdl: boolean;
  hdr: boolean;
  hdr10Plus: boolean;
  dv: boolean;
  hevc: boolean;
  avc: boolean;
  av1: boolean;
  truehd: boolean;
  atmos: boolean;
  dtshd: boolean;
  aac: boolean;
  score: number;
}

export interface TorrentSearchResult {
  source: string;
  imdbId: string;
  type: string;
  season: number;
  episode: number;
  targetQuality: number;
  count: number;
  releases: TorrentRelease[];
}

export function getTorrentdUrl(): string {
  if (typeof window === "undefined") return DEFAULT_TORRENTD_URL;
  try {
    const stored = window.localStorage.getItem(TORRENTD_URL_KEY)?.trim();
    if (stored) return stored.replace(/\/$/, "");
    const configured = process.env.NEXT_PUBLIC_TORRENTD_URL?.trim();
    if (configured) return configured.replace(/\/$/, "");
  } catch {
    // ignore storage access errors
  }
  return DEFAULT_TORRENTD_URL;
}

export function setTorrentdUrl(url: string): void {
  try {
    window.localStorage.setItem(TORRENTD_URL_KEY, url.trim().replace(/\/$/, ""));
  } catch {
    // ignore
  }
}

export function getTorrentdToken(): string {
  if (typeof window === "undefined") return "";
  try {
    return window.localStorage.getItem(TORRENTD_TOKEN_KEY)?.trim() ?? "";
  } catch {
    return "";
  }
}

export function setTorrentdToken(token: string): void {
  try {
    window.localStorage.setItem(TORRENTD_TOKEN_KEY, token.trim());
  } catch {
    // ignore
  }
}

function torrentdHeaders(extra?: HeadersInit): Headers {
  const headers = new Headers(extra);
  const token = getTorrentdToken();
  if (token) headers.set("Authorization", `Bearer ${token}`);
  return headers;
}

export async function detectTorrentd(baseUrl = getTorrentdUrl()): Promise<TorrentdHealth | null> {
  try {
    const controller = new AbortController();
    const timer = window.setTimeout(() => controller.abort(), 900);
    const res = await fetch(`${baseUrl}/health`, {
      headers: torrentdHeaders(),
      signal: controller.signal,
    });
    window.clearTimeout(timer);
    if (!res.ok) return null;
    const data = (await res.json()) as TorrentdHealth;
    return data?.ok ? data : null;
  } catch {
    return null;
  }
}

export async function openTorrent(input: OpenTorrentInput, baseUrl = getTorrentdUrl()): Promise<TorrentSession> {
  const res = await fetch(`${baseUrl}/open`, {
    method: "POST",
    headers: torrentdHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(input),
  });
  const data = (await res.json()) as { ok?: boolean; torrent?: TorrentSession; error?: string };
  if (!res.ok || !data.ok || !data.torrent) throw new Error(data.error || `torrentd open failed (${res.status})`);
  return data.torrent;
}

export async function fetchTorrent(id: string, baseUrl = getTorrentdUrl()): Promise<TorrentSession> {
  const res = await fetch(`${baseUrl}/torrents/${encodeURIComponent(id)}`, {
    headers: torrentdHeaders(),
  });
  const data = (await res.json()) as { ok?: boolean; torrent?: TorrentSession; error?: string };
  if (!res.ok || !data.ok || !data.torrent) throw new Error(data.error || `torrentd status failed (${res.status})`);
  return data.torrent;
}

export async function selectTorrentFile(id: string, fileIdx: number, baseUrl = getTorrentdUrl()): Promise<TorrentSession> {
  const res = await fetch(`${baseUrl}/torrents/${encodeURIComponent(id)}/select`, {
    method: "POST",
    headers: torrentdHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ fileIdx }),
  });
  const data = (await res.json()) as { ok?: boolean; torrent?: TorrentSession; error?: string };
  if (!res.ok || !data.ok || !data.torrent) throw new Error(data.error || `torrentd select failed (${res.status})`);
  return data.torrent;
}

export async function deleteTorrent(id: string, baseUrl = getTorrentdUrl()): Promise<void> {
  await fetch(`${baseUrl}/torrents/${encodeURIComponent(id)}`, {
    method: "DELETE",
    headers: torrentdHeaders(),
  }).catch(() => {});
}

export function torrentStreamUrl(id: string, fileIdx: number, baseUrl = getTorrentdUrl()): string {
  const token = getTorrentdToken();
  const query = token ? `?token=${encodeURIComponent(token)}` : "";
  return `${baseUrl}/stream/${encodeURIComponent(id)}/${fileIdx}${query}`;
}

export async function createRemux(
  input: { torrentId: string; fileIdx?: number; hevc?: boolean; startSeconds?: number },
  baseUrl = getTorrentdUrl(),
  signal?: AbortSignal,
): Promise<RemuxInfo> {
  const res = await fetch(`${baseUrl}/remux`, {
    method: "POST",
    headers: torrentdHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify(input),
    signal,
  });
  const data = (await res.json()) as { ok?: boolean; remux?: RemuxInfo; error?: string };
  if (!res.ok || !data.ok || !data.remux) throw new Error(data.error || `torrentd remux failed (${res.status})`);
  return data.remux;
}

export async function fetchRemuxStatus(id: string, baseUrl = getTorrentdUrl()): Promise<RemuxInfo> {
  const res = await fetch(`${baseUrl}/remux/${encodeURIComponent(id)}/status`, {
    headers: torrentdHeaders(),
  });
  const data = (await res.json()) as { ok?: boolean; remux?: RemuxInfo; error?: string };
  if (!res.ok || !data.ok || !data.remux) throw new Error(data.error || `torrentd remux status failed (${res.status})`);
  return data.remux;
}

export async function deleteRemux(id: string, baseUrl = getTorrentdUrl()): Promise<void> {
  await fetch(`${baseUrl}/remux/${encodeURIComponent(id)}`, {
    method: "DELETE",
    headers: torrentdHeaders(),
  }).catch(() => {});
}

/**
 * Free torrent release search via the backend's Torrentio/Comet indexers.
 * No debrid key required; returns ranked releases for use with torrentd.
 */
export async function searchTorrentReleases(
  titleId: string,
  options: {
    title?: string;
    year?: number;
    season?: number;
    episode?: number;
    quality?: number;
    limit?: number;
    signal?: AbortSignal;
  } = {},
): Promise<TorrentSearchResult> {
  const query = new URLSearchParams({ id: titleId });
  if (options.title) query.set("title", options.title);
  if (options.year) query.set("year", String(options.year));
  if (options.season) query.set("season", String(options.season));
  if (options.episode) query.set("episode", String(options.episode));
  if (options.quality) query.set("quality", String(options.quality));
  if (options.limit) query.set("limit", String(options.limit));
  const res = await fetch(`${getApiBase()}/api/torrents/search?${query.toString()}`, {
    signal: options.signal,
  });
  if (!res.ok) throw new Error(`torrent search failed (${res.status})`);
  return (await res.json()) as TorrentSearchResult;
}
