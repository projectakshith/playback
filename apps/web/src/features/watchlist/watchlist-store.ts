"use client";

import { useSyncExternalStore } from "react";

const storageKey = "playback:watchlist";
const changeEvent = "playback:watchlist-change";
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

function parseIds(value: string): string[] {
  try {
    const result: unknown = JSON.parse(value);
    return Array.isArray(result) ? result.filter((id): id is string => typeof id === "string") : [];
  } catch {
    return [];
  }
}

export function useWatchlist() {
  return parseIds(useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot));
}

export function toggleWatchlist(id: string) {
  const ids = parseIds(getSnapshot());
  const next = JSON.stringify(ids.includes(id) ? ids.filter((item) => item !== id) : [...ids, id]);

  fallbackSnapshot = next;
  try {
    window.localStorage.setItem(storageKey, next);
  } catch {
    // Keep the session's selections available if storage is disabled.
  }
  window.dispatchEvent(new Event(changeEvent));
}
