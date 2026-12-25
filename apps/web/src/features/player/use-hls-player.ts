"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Hls from "hls.js";
import type { AudioOption, QualityOption, StreamSource } from "./types";
import { getConnection, resolveNetworkProfile, type NetworkMode, type NetworkProfile } from "./bandwidth";
import { resolutionHeight } from "./source-quality";

interface UseHlsPlayerOptions {
  networkMode?: NetworkMode;
  /** Resume position in seconds applied once the new source has metadata. */
  startPosition?: number;
  autoPlay?: boolean;
  /** Called after retries are exhausted for the active source. */
  onSourceFailed?: (reason: string) => void;
  /** Called with the actual HLS ladder once the manifest is parsed. */
  onLadder?: (maxHeight: number, maxBitrateKbps: number) => void;
}

function languageDisplayName(code: string): string {
  const trimmed = code.trim();
  if (!trimmed) return "";
  try {
    const locale = typeof navigator !== "undefined" ? navigator.language : "en";
    const display = new Intl.DisplayNames([locale], { type: "language" });
    return display.of(trimmed) ?? trimmed.toUpperCase();
  } catch {
    return trimmed.toUpperCase();
  }
}

function audioTrackLabel(track: { name?: string; lang?: string }, id: number): string {
  const name = track.name?.trim();
  const langLabel = track.lang ? languageDisplayName(track.lang) : "";
  if (name) {
    // If the manifest only names the track with a raw language code, show the
    // friendly language name; otherwise keep the descriptive track name.
    if (track.lang && name.toLowerCase() === track.lang.toLowerCase() && langLabel) return langLabel;
    return langLabel && !name.toLowerCase().includes(langLabel.toLowerCase())
      ? `${name} · ${langLabel}`
      : name;
  }
  if (langLabel) return langLabel;
  if (track.lang) return track.lang.toUpperCase();
  return `Audio ${id + 1}`;
}

function applyNetworkProfile(hls: Hls, profile: NetworkProfile) {
  hls.config.maxBufferLength = profile.maxBufferLength;
  hls.config.maxMaxBufferLength = profile.maxMaxBufferLength;
  hls.config.maxBufferSize = profile.maxBufferSize;
  hls.config.backBufferLength = profile.backBufferLength;
  hls.config.abrEwmaDefaultEstimate = profile.abrEwmaDefaultEstimate;
  hls.config.abrBandWidthUpFactor = profile.abrBandWidthUpFactor;
  hls.config.capLevelToPlayerSize = true;

  // Map the height cap onto hls.js's level index. Prefer the highest level
  // within the cap; if every level is above it, cap to the lowest available.
  let bestIndex = -1;
  let bestHeight = -1;
  let lowestIndex = -1;
  let lowestHeight = Number.POSITIVE_INFINITY;
  hls.levels.forEach((level, index) => {
    const height = level.height || 0;
    if (height <= 0) return;
    if (height <= profile.maxHeight && height > bestHeight) {
      bestHeight = height;
      bestIndex = index;
    }
    if (height < lowestHeight) {
      lowestHeight = height;
      lowestIndex = index;
    }
  });
  hls.autoLevelCapping = bestIndex >= 0 ? bestIndex : lowestIndex;
}

export function useHlsPlayer(source: StreamSource | undefined, options: UseHlsPlayerOptions = {}) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const hlsRef = useRef<Hls | null>(null);
  const onSourceFailedRef = useRef(options.onSourceFailed);
  const onLadderRef = useRef(options.onLadder);
  const startPositionRef = useRef(options.startPosition ?? 0);
  const autoPlayRef = useRef(options.autoPlay ?? true);
  const networkModeRef = useRef<NetworkMode>(options.networkMode ?? "auto");
  const preferredAudioLangRef = useRef<string | null>(null);

  useEffect(() => {
    onSourceFailedRef.current = options.onSourceFailed;
    onLadderRef.current = options.onLadder;
    startPositionRef.current = options.startPosition ?? 0;
    autoPlayRef.current = options.autoPlay ?? true;
    networkModeRef.current = options.networkMode ?? "auto";
  });

  const [qualities, setQualities] = useState<QualityOption[]>([]);
  const [activeQuality, setActiveQuality] = useState(-1);
  const [currentLevel, setCurrentLevel] = useState(-1);
  const [currentHeight, setCurrentHeight] = useState(0);
  const [currentBitrateKbps, setCurrentBitrateKbps] = useState(0);
  const [audioTracks, setAudioTracks] = useState<AudioOption[]>([]);
  const [activeAudio, setActiveAudio] = useState(0);
  const [streamError, setStreamError] = useState<string | null>(null);

  const sourceUrl = source?.url;
  const sourceType = source?.type;
  const isRemux = source?.timelineOffsetSeconds !== undefined;

  useEffect(() => {
    const video = videoRef.current;
    if (!video || !sourceUrl || !sourceType) return;

    hlsRef.current?.destroy();
    hlsRef.current = null;

    let failed = false;
    let networkRetries = 0;
    let mediaRetries = 0;
    let disposed = false;
    let retryTimer: number | null = null;
    let waitingForNetwork = false;
    let recoverInPlace: (() => boolean) | null = null;
    const started = { value: false };
    let lastProgressAt = Date.now();
    let lastMediaTime = -1;
    let sourceStartedAt = Date.now();
    let stallRecoveryStage = 0;
    let startupFallbackUsed = false;
    let steppedDown = false;
    let stableSince = 0;
    let restoreLadder: (() => void) | null = null;
    let stepDownQuality: (() => boolean) | null = null;
    let reloadAtCurrent: (() => boolean) | null = null;

    setStreamError(null);
    setQualities([]);
    setActiveQuality(-1);
    setCurrentLevel(-1);
    setCurrentHeight(0);
    setCurrentBitrateKbps(0);
    setAudioTracks([]);
    setActiveAudio(0);

    const isOffline = () => typeof navigator !== "undefined" && navigator.onLine === false;
    const fail = (reason: string) => {
      if (failed || disposed) return;
      // A device-wide network loss is not evidence against this source. Wait
      // for connectivity and retry the same source instead of poisoning
      // health and cycling through providers.
      if (isOffline() && /network|timed out|stalled|fatal/i.test(reason)) {
        waitingForNetwork = true;
        setStreamError(null);
        lastProgressAt = Date.now();
        return;
      }
      failed = true;
      setStreamError("Unable to play this source.");
      onSourceFailedRef.current?.(reason);
    };

    const onOnline = () => {
      if (disposed || failed || !waitingForNetwork) return;
      waitingForNetwork = false;
      networkRetries = 0;
      mediaRetries = 0;
      stallRecoveryStage = 0;
      startupFallbackUsed = false;
      sourceStartedAt = Date.now();
      lastProgressAt = Date.now();
      setStreamError(null);
      recoverInPlace?.();
    };
    window.addEventListener("online", onOnline);

    // Stall / startup watchdog: hls.js can sit in a non-fatal buffering state
    // for a long time on a slow or low-bitrate-constrained source. A stalled
    // stream gets one in-place recovery attempt before switching; a source
    // that never starts (12 s) falls over so the UI cannot hang forever.
    const markProgress = () => {
      if (document.hidden) return;
      if (video.currentTime > lastMediaTime + 0.05 || video.readyState >= 3) {
        lastMediaTime = video.currentTime;
        lastProgressAt = Date.now();
        if (video.currentTime > 0.2) started.value = true;
        if (stallRecoveryStage > 0) stallRecoveryStage = 0;
        if (steppedDown) {
          if (stableSince === 0) stableSince = Date.now();
          else if (Date.now() - stableSince > 20_000) {
            steppedDown = false;
            stableSince = 0;
            restoreLadder?.();
          }
        }
      }
    };
    const onPlaying = () => {
      started.value = true;
      lastProgressAt = Date.now();
      lastMediaTime = video.currentTime;
    };
    const onVisibility = () => {
      if (document.hidden) return;
      lastProgressAt = Date.now();
      lastMediaTime = video.currentTime;
    };
    document.addEventListener("visibilitychange", onVisibility);
    video.addEventListener("timeupdate", markProgress);
    video.addEventListener("playing", onPlaying);
    const watchdog = window.setInterval(() => {
      if (disposed || failed) return;
      const now = Date.now();
      if (document.hidden || video.paused || video.ended) {
        lastProgressAt = now;
        return;
      }
      if (!started.value) {
        const elapsed = now - sourceStartedAt;
        if (elapsed > 12_000 && !startupFallbackUsed) {
          startupFallbackUsed = true;
          steppedDown = true;
          stableSince = 0;
          if (!stepDownQuality?.()) recoverInPlace?.();
          return;
        }
        if (elapsed > 28_000) fail("timed out starting");
        return;
      }
      const stalledMs = now - lastProgressAt;
      if (stalledMs > 10_000 && stallRecoveryStage === 0) {
        stallRecoveryStage = 1;
        lastProgressAt = now;
        recoverInPlace?.();
        return;
      }
      if (stalledMs > 12_000 && stallRecoveryStage === 1) {
        stallRecoveryStage = 2;
        lastProgressAt = now;
        steppedDown = true;
        stableSince = 0;
        if (!stepDownQuality?.()) recoverInPlace?.();
        return;
      }
      if (stalledMs > 14_000 && stallRecoveryStage === 2) {
        stallRecoveryStage = 3;
        lastProgressAt = now;
        reloadAtCurrent?.();
        return;
      }
      if (stalledMs > 16_000 && stallRecoveryStage >= 3) {
        fail("playback stalled");
      }
    }, 2000);

    // Resume at the position preserved across source/server switches.
    const applyStartPosition = () => {
      if (isRemux) return;
      const target = startPositionRef.current;
      if (!Number.isFinite(target) || target <= 2) return;
      const duration = Number.isFinite(video.duration) ? video.duration : 0;
      video.currentTime = duration > 0 ? Math.min(target, Math.max(0, duration - 1)) : target;
    };
    video.addEventListener("loadedmetadata", applyStartPosition);

    const tryAutoplay = () => {
      if (!autoPlayRef.current) return;
      // Never force mute. If the browser blocks unmuted autoplay, stay paused
      // and let the user press play with a real user gesture.
      void video.play().catch(() => {});
    };

    if (sourceType === "hls" && Hls.isSupported()) {
      const initialProfile = resolveNetworkProfile(networkModeRef.current);
      const hls = new Hls({
        enableWorker: true,
        lowLatencyMode: false,
        capLevelToPlayerSize: true,
        // Local torrent remux playlists are EVENT (growing) until ffmpeg ends;
        // start them at 0 instead of hls.js's default live-edge sync position.
        startPosition: isRemux ? 0 : -1,
        // Live sports streams should feel live: keep playback within a few
        // seconds of the edge instead of hls.js's default 3-segment lag.
        ...(source?.live ? { liveSyncDuration: 4, liveMaxLatencyDuration: 30 } : {}),
        backBufferLength: initialProfile.backBufferLength,
        maxBufferLength: initialProfile.maxBufferLength,
        maxMaxBufferLength: initialProfile.maxMaxBufferLength,
        maxBufferSize: initialProfile.maxBufferSize,
        abrEwmaDefaultEstimate: initialProfile.abrEwmaDefaultEstimate,
        abrBandWidthUpFactor: initialProfile.abrBandWidthUpFactor,
        testBandwidth: initialProfile.testBandwidth,
        startFragPrefetch: !initialProfile.lowBandwidth,
      });
      hlsRef.current = hls;
      recoverInPlace = () => {
        if (disposed || failed) return false;
        hls.startLoad();
        if (autoPlayRef.current) void video.play().catch(() => {});
        return true;
      };
      stepDownQuality = () => {
        if (disposed || failed || hls.levels.length < 2) return false;
        let lowestIndex = 0;
        let lowestBitrate = Number.POSITIVE_INFINITY;
        hls.levels.forEach((level, idx) => {
          const bitrate = level.bitrate || Number.MAX_SAFE_INTEGER;
          if (bitrate < lowestBitrate) {
            lowestBitrate = bitrate;
            lowestIndex = idx;
          }
        });
        hls.autoLevelCapping = lowestIndex;
        hls.nextLoadLevel = lowestIndex;
        hls.currentLevel = lowestIndex;
        const pos = Number.isFinite(video.currentTime) && video.currentTime > 0 ? video.currentTime : -1;
        hls.startLoad(pos);
        if (autoPlayRef.current) void video.play().catch(() => {});
        return true;
      };
      restoreLadder = () => {
        if (disposed || failed) return;
        applyNetworkProfile(hls, resolveNetworkProfile(networkModeRef.current));
        hls.currentLevel = -1;
      };
      reloadAtCurrent = () => {
        if (disposed || failed) return false;
        const pos = Number.isFinite(video.currentTime) && video.currentTime > 0 ? video.currentTime : -1;
        hls.stopLoad();
        hls.recoverMediaError();
        hls.startLoad(pos);
        if (autoPlayRef.current) void video.play().catch(() => {});
        return true;
      };
      hls.loadSource(sourceUrl);
      hls.attachMedia(video);

      const syncCurrentLevel = (index: number) => {
        setCurrentLevel(index);
        const level = index >= 0 ? hls.levels[index] : undefined;
        setCurrentHeight(level?.height ?? 0);
        setCurrentBitrateKbps(level?.bitrate ? Math.round(level.bitrate / 1000) : 0);
      };

      const syncAudioTracks = () => {
        const tracks = hls.audioTracks ?? [];
        if (tracks.length === 0) return;
        setAudioTracks(
          tracks.map((track, id) => ({
            id,
            name: audioTrackLabel(track, id),
            lang: track.lang || "",
          })),
        );
        const preferredLang = preferredAudioLangRef.current;
        if (preferredLang) {
          const match = tracks.findIndex((track) => (track.lang || "").toLowerCase() === preferredLang);
          if (match >= 0 && hls.audioTrack !== match) {
            hls.audioTrack = match;
          }
        }
        setActiveAudio(hls.audioTrack >= 0 ? hls.audioTrack : 0);
      };

      hls.on(Hls.Events.AUDIO_TRACKS_UPDATED, syncAudioTracks);
      hls.on(Hls.Events.AUDIO_TRACK_SWITCHED, (_, data) => {
        if (typeof data.id === "number") setActiveAudio(data.id);
      });

      hls.on(Hls.Events.MANIFEST_PARSED, () => {
        applyNetworkProfile(hls, resolveNetworkProfile(networkModeRef.current));

        const observedHeight = hls.levels.reduce(
          (max, level) => Math.max(max, resolutionHeight(level.width || 0, level.height || 0)),
          0,
        );
        const observedBitrate = hls.levels.reduce((max, level) => Math.max(max, level.bitrate || 0), 0);
        if (observedHeight > 0) onLadderRef.current?.(observedHeight, Math.round(observedBitrate / 1000));

        const levelOptions: QualityOption[] = hls.levels
          .map((level, index) => {
            const height = level.height || 0;
            const bitrateKbps = level.bitrate ? Math.round(level.bitrate / 1000) : 0;
            const parts: string[] = [];
            parts.push(height ? `${height}p` : `Level ${index + 1}`);
            if (bitrateKbps > 0) parts.push(`${(bitrateKbps / 1000).toFixed(1)} Mbps`);
            return { index, height, bitrateKbps, label: parts.join(" · ") };
          })
          .sort((a, b) => b.height - a.height || (b.bitrateKbps ?? 0) - (a.bitrateKbps ?? 0));

        setQualities([{ index: -1, label: "Auto", height: 0 }, ...levelOptions]);

        syncAudioTracks();

        if (hls.currentLevel >= 0) syncCurrentLevel(hls.currentLevel);
        tryAutoplay();
      });

      hls.on(Hls.Events.LEVEL_SWITCHED, (_, data) => {
        syncCurrentLevel(data.level);
      });

      hls.on(Hls.Events.ERROR, (_, data) => {
        if (!data.fatal || disposed) return;

        if (data.type === Hls.ErrorTypes.NETWORK_ERROR) {
          if (networkRetries < 3) {
            networkRetries += 1;
            if (networkRetries === 2) {
              steppedDown = true;
              stableSince = 0;
              stepDownQuality?.();
            }
            const delay = [600, 1400, 2600][networkRetries - 1] ?? 1500;
            retryTimer = window.setTimeout(() => {
              if (!disposed) {
                const pos = Number.isFinite(video.currentTime) && video.currentTime > 0 ? video.currentTime : -1;
                hls.startLoad(pos);
              }
            }, delay);
          } else {
            fail("network error");
          }
          return;
        }
        if (data.type === Hls.ErrorTypes.MEDIA_ERROR) {
          if (mediaRetries < 2) {
            mediaRetries += 1;
            if (mediaRetries === 2) hls.swapAudioCodec();
            hls.recoverMediaError();
          } else {
            fail("media error");
          }
          return;
        }
        fail("fatal stream error");
      });

      const conn = getConnection();
      const onConnectionChange = () => {
        if (disposed) return;
        applyNetworkProfile(hls, resolveNetworkProfile(networkModeRef.current, getConnection()));
      };
      conn?.addEventListener?.("change", onConnectionChange);

      return () => {
        disposed = true;
        if (retryTimer !== null) window.clearTimeout(retryTimer);
        conn?.removeEventListener?.("change", onConnectionChange);
        window.clearInterval(watchdog);
        window.removeEventListener("online", onOnline);
        document.removeEventListener("visibilitychange", onVisibility);
        video.removeEventListener("timeupdate", markProgress);
        video.removeEventListener("playing", onPlaying);
        video.removeEventListener("loadedmetadata", applyStartPosition);
        hls.destroy();
        if (hlsRef.current === hls) hlsRef.current = null;
      };
    }

    // Native HLS (Safari) or progressive MP4.
    let nativeRetries = 0;
    const onNativeError = () => {
      if (disposed) return;
      const code = video.error?.code;
      const reason =
        code === 2 ? "network error" : code === 3 ? "decode error" : code === 4 ? "unsupported stream" : "playback error";
      if (code === 2 && nativeRetries < 1) {
        nativeRetries += 1;
        video.load();
        tryAutoplay();
        return;
      }
      fail(reason);
    };

    recoverInPlace = () => {
      if (disposed || failed) return false;
      video.load();
      tryAutoplay();
      return true;
    };
    video.addEventListener("error", onNativeError);
    video.src = sourceUrl;
    tryAutoplay();

    return () => {
      disposed = true;
      if (retryTimer !== null) window.clearTimeout(retryTimer);
      window.clearInterval(watchdog);
      window.removeEventListener("online", onOnline);
      document.removeEventListener("visibilitychange", onVisibility);
      video.removeEventListener("timeupdate", markProgress);
      video.removeEventListener("playing", onPlaying);
      video.removeEventListener("loadedmetadata", applyStartPosition);
      video.removeEventListener("error", onNativeError);
      video.removeAttribute("src");
      video.load();
    };
  }, [sourceUrl, sourceType, isRemux]);

  // Apply bandwidth mode changes live without recreating the player.
  useEffect(() => {
    const hls = hlsRef.current;
    if (!hls) return;
    applyNetworkProfile(hls, resolveNetworkProfile(options.networkMode ?? "auto"));
  }, [options.networkMode]);

  const setQuality = useCallback((index: number) => {
    setActiveQuality(index);
    if (hlsRef.current) {
      hlsRef.current.currentLevel = index;
    }
  }, []);

  const setAudioTrack = useCallback((id: number) => {
    setActiveAudio(id);
    const hls = hlsRef.current;
    if (!hls) return;
    const track = hls.audioTracks?.[id];
    if (track?.lang) preferredAudioLangRef.current = track.lang.toLowerCase();
    hls.audioTrack = id;
  }, []);

  // Jump a live stream back to the live edge and resume playback.
  const goToLive = useCallback(() => {
    const video = videoRef.current;
    if (!video) return;
    const hls = hlsRef.current;
    const livePos = hls?.liveSyncPosition;
    let target: number | null = null;
    if (typeof livePos === "number" && Number.isFinite(livePos)) {
      target = livePos;
    } else if (video.buffered.length > 0) {
      target = Math.max(0, video.buffered.end(video.buffered.length - 1) - 1);
    }
    if (target !== null) {
      video.currentTime = target;
      void video.play().catch(() => {});
    }
  }, []);

  return {
    videoRef,
    qualities,
    activeQuality,
    currentLevel,
    currentHeight,
    currentBitrateKbps,
    setQuality,
    audioTracks,
    activeAudio,
    setAudioTrack,
    goToLive,
    streamError,
  };
}

export function srtToVttBlobUrl(rawText: string, filename: string): string {
  const isVtt = filename.toLowerCase().endsWith(".vtt") || rawText.trimStart().startsWith("WEBVTT");
  const normalized = isVtt
    ? rawText
    : `WEBVTT\n\n${rawText.replace(/\r/g, "").replace(/(\d{2}:\d{2}:\d{2}),(\d{3})/g, "$1.$2")}`;
  const blob = new Blob([normalized], { type: "text/vtt" });
  return URL.createObjectURL(blob);
}
