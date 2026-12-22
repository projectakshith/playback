"use client";

import { useSyncExternalStore } from "react";

interface NetworkInfo {
  saveData?: boolean;
  effectiveType?: string;
  addEventListener?: (type: string, listener: () => void) => void;
  removeEventListener?: (type: string, listener: () => void) => void;
}

function getConnection(): NetworkInfo | undefined {
  if (typeof navigator === "undefined") return undefined;
  return (navigator as Navigator & { connection?: NetworkInfo }).connection;
}

function readIsSlow(): boolean {
  const conn = getConnection();
  if (!conn) return false;
  if (conn.saveData) return true;
  return conn.effectiveType === "slow-2g" || conn.effectiveType === "2g" || conn.effectiveType === "3g";
}

function subscribe(listener: () => void): () => void {
  const conn = getConnection();
  if (!conn?.addEventListener) return () => {};
  conn.addEventListener("change", listener);
  return () => conn.removeEventListener?.("change", listener);
}

// Hydration-safe hook: server snapshot is always false (full Retina quality).
export function useSlowConnection(): boolean {
  return useSyncExternalStore(subscribe, readIsSlow, () => false);
}

// Preserves full Retina quality on normal/fast connections and only steps down
// one TMDB slot size when Save-Data or 2G/3G is explicitly active.
export function adaptTMDBImage(src: string, slot: "poster" | "backdrop" | "hero", slow: boolean): string {
  if (!src || !slow) return src;
  if (slot === "hero") return src.replace("/tmdb/original/", "/tmdb/w780/").replace("/tmdb/w1280/", "/tmdb/w780/");
  if (slot === "backdrop") return src.replace("/tmdb/w1280/", "/tmdb/w780/").replace("/tmdb/w780/", "/tmdb/w500/");
  return src.replace("/tmdb/w500/", "/tmdb/w342/");
}
