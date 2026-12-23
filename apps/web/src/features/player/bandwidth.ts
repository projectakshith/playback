"use client";

import { useCallback, useMemo, useSyncExternalStore } from "react";

export type NetworkMode = "auto" | "saver" | "off";

export interface ConnectionLike extends EventTarget {
  effectiveType?: string;
  downlink?: number;
  rtt?: number;
  saveData?: boolean;
}

export interface NetworkProfile {
  mode: NetworkMode;
  label: string;
  lowBandwidth: boolean;
  verySlow: boolean;
  effectiveType?: string;
  downlinkMbps?: number;
  saveData: boolean;
  /** Maximum vertical resolution ABR is allowed to climb to. */
  maxHeight: number;
  maxBufferLength: number;
  maxMaxBufferLength: number;
  /** Forward buffer cap in bytes so long sessions do not grow memory unboundedly. */
  maxBufferSize: number;
  backBufferLength: number;
  abrEwmaDefaultEstimate: number;
  /** How eagerly ABR may step up (hls.js default 0.7). */
  abrBandWidthUpFactor: number;
  /** Skip the first-fragment bandwidth probe when a high starting rung is preferred. */
  testBandwidth: boolean;
}

const STORAGE_KEY = "playback.networkMode";

const MODE_LABELS: Record<NetworkMode, string> = {
  auto: "Auto",
  saver: "Data saver",
  off: "High quality",
};

export function getConnection(): ConnectionLike | undefined {
  if (typeof navigator === "undefined") return undefined;
  const nav = navigator as Navigator & {
    connection?: ConnectionLike;
    mozConnection?: ConnectionLike;
    webkitConnection?: ConnectionLike;
  };
  return nav.connection ?? nav.mozConnection ?? nav.webkitConnection;
}

export function readStoredNetworkMode(): NetworkMode {
  if (typeof window === "undefined") return "auto";
  try {
    const stored = window.localStorage.getItem(STORAGE_KEY);
    if (stored === "auto" || stored === "saver" || stored === "off") return stored;
  } catch {
    // Storage can be unavailable in private browsing; fall back to auto.
  }
  return "auto";
}

export function resolveNetworkProfile(mode: NetworkMode, connection = getConnection()): NetworkProfile {
  const effectiveType = connection?.effectiveType;
  const downlinkMbps = typeof connection?.downlink === "number" ? connection.downlink : undefined;
  const saveData = Boolean(connection?.saveData);

  const verySlow =
    saveData ||
    effectiveType === "slow-2g" ||
    effectiveType === "2g" ||
    (downlinkMbps !== undefined && downlinkMbps < 0.5);
  const connectionWeak = verySlow || effectiveType === "3g" || (downlinkMbps !== undefined && downlinkMbps < 2);

  const lowBandwidth = mode === "saver" || (mode === "auto" && (connectionWeak || saveData));
  const estimatedMbps = downlinkMbps ?? (saveData ? 0.4 : connectionWeak ? 0.8 : 5);

  if (lowBandwidth) {
    const maxHeight = verySlow ? 360 : 480;
    const estimate = Math.round(Math.min(1_500_000, Math.max(350_000, estimatedMbps * 1_000_000 * 0.75)));
    return {
      mode,
      label: mode === "saver" ? MODE_LABELS.saver : "Low bandwidth",
      lowBandwidth: true,
      verySlow,
      effectiveType,
      downlinkMbps,
      saveData,
      maxHeight,
      maxBufferLength: 12,
      maxMaxBufferLength: 30,
      maxBufferSize: verySlow ? 20 * 1024 * 1024 : 30 * 1024 * 1024,
      backBufferLength: 20,
      abrEwmaDefaultEstimate: estimate,
      abrBandWidthUpFactor: 0.6,
      testBandwidth: true,
    };
  }

  if (mode === "auto" && downlinkMbps !== undefined && downlinkMbps < 5) {
    const estimate = Math.round(Math.min(3_500_000, Math.max(1_200_000, (downlinkMbps ?? 2) * 1_000_000 * 0.8)));
    return {
      mode,
      label: "Constrained",
      lowBandwidth: false,
      verySlow: false,
      effectiveType,
      downlinkMbps,
      saveData,
      maxHeight: 720,
      maxBufferLength: 20,
      maxMaxBufferLength: 45,
      maxBufferSize: 60 * 1024 * 1024,
      backBufferLength: 45,
      abrEwmaDefaultEstimate: estimate,
      abrBandWidthUpFactor: 0.75,
      testBandwidth: true,
    };
  }

  if (mode === "off") {
    return {
      mode,
      label: MODE_LABELS.off,
      lowBandwidth: false,
      verySlow: false,
      effectiveType,
      downlinkMbps,
      saveData,
      maxHeight: 2160,
      maxBufferLength: 30,
      maxMaxBufferLength: 90,
      maxBufferSize: 240 * 1024 * 1024,
      backBufferLength: 120,
      abrEwmaDefaultEstimate: 8_000_000,
      abrBandWidthUpFactor: 0.9,
      // Start on a high rung immediately; ABR still steps down if the first
      // fragments cannot keep up.
      testBandwidth: false,
    };
  }

  return {
    mode,
    label: MODE_LABELS.auto,
    lowBandwidth: false,
    verySlow: false,
    effectiveType,
    downlinkMbps,
    saveData,
    maxHeight: 1080,
    maxBufferLength: 30,
    maxMaxBufferLength: 60,
    maxBufferSize: 120 * 1024 * 1024,
    backBufferLength: 90,
    abrEwmaDefaultEstimate: 5_000_000,
    abrBandWidthUpFactor: 0.8,
    testBandwidth: true,
  };
}

export const NETWORK_MODE_OPTIONS: { value: NetworkMode; label: string; hint: string }[] = [
  { value: "auto", label: "Auto", hint: "Adapts to connection" },
  { value: "saver", label: "Data saver", hint: "Caps at 480p / 360p" },
  { value: "off", label: "High quality", hint: "Allows up to 4K" },
];

const MODE_EVENT = "playback:network-mode-change";

function subscribeNetworkMode(callback: () => void) {
  if (typeof window === "undefined") return () => {};
  window.addEventListener("storage", callback);
  window.addEventListener(MODE_EVENT, callback);
  return () => {
    window.removeEventListener("storage", callback);
    window.removeEventListener(MODE_EVENT, callback);
  };
}

function getNetworkModeServerSnapshot(): NetworkMode {
  return "auto";
}

function subscribeConnection(callback: () => void) {
  const connection = getConnection();
  if (!connection?.addEventListener) return () => {};
  connection.addEventListener("change", callback);
  return () => connection.removeEventListener("change", callback);
}

function getConnectionServerSnapshot(): ConnectionLike | undefined {
  return undefined;
}

export function useNetworkMode() {
  const mode = useSyncExternalStore(subscribeNetworkMode, readStoredNetworkMode, getNetworkModeServerSnapshot);
  const connection = useSyncExternalStore(subscribeConnection, getConnection, getConnectionServerSnapshot);

  const setMode = useCallback((next: NetworkMode) => {
    try {
      window.localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // Ignore storage failures; at least notify listeners in this tab.
    }
    window.dispatchEvent(new Event(MODE_EVENT));
  }, []);

  const profile = useMemo(() => resolveNetworkProfile(mode, connection), [mode, connection]);

  return { mode, setMode, profile };
}
