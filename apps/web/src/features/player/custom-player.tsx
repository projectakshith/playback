"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type ChangeEvent, type DragEvent } from "react";
import Link from "next/link";
import {
  AudioLines,
  ArrowLeft,
  Captions,
  Camera,
  Activity,
  Check,
  ChevronLeft,
  ChevronRight,
  Contrast,
  Eye,
  FastForward,
  Gauge,
  HardDriveDownload,
  Keyboard,
  Layers,
  Maximize,
  Minimize,
  Moon,
  Pause,
  PictureInPicture2,
  Play,
  RefreshCw,
  Repeat,
  RotateCcw,
  RotateCw,
  Settings,
  SkipForward,
  SlidersHorizontal,
  Sparkles,
  Volume2,
  VolumeX,
  Wifi,
  X,
} from "lucide-react";
import { SegmentLoader } from "@/components/ui/segment-loader";
import type { MediaTitle } from "@/features/catalog/types";
import type { PlaybackPlan, StreamSource, SubtitleTrack } from "./types";
import { srtToVttBlobUrl, useHlsPlayer } from "./use-hls-player";
import { NETWORK_MODE_OPTIONS, useNetworkMode } from "./bandwidth";
import { saveWatchProgress, useWatchProgress } from "./continue-watching-store";
import { PLAYBACK_PROVIDERS, type ProviderProgress } from "./providers";
import {
  createRemux,
  DEFAULT_TORRENT_TRACKERS,
  deleteRemux,
  deleteTorrent,
  detectTorrentd,
  fetchTorrent,
  fetchRemuxStatus,
  openTorrent,
  searchTorrentReleases,
  torrentStreamUrl,
  type RemuxInfo,
  type TorrentdHealth,
  type TorrentRelease,
  type TorrentSession,
} from "./local-torrent";
import styles from "./custom-player.module.css";
import { pictureFilter, picturePresets, saveVideoFrame, useAmbientLight, useAudioControls, type PicturePreset } from "./player-tools";
import { PlayerStats } from "./player-stats";
import {
  aspectRatioLabel,
  barsAreEqual,
  computeZoomFillTransform,
  formatBarsSummary,
  hasBakedBars,
  mergeVideoBars,
  sampleVideoBars,
  type VideoBars,
} from "./video-fit";
import { usePlayerToggle } from "./player-toggle";
import { SOURCE_HEALTH_EVENT, clearSourceCooldown, rankSources, recordObservedLadder, recordSourceOutcome, sourceHealthLabel } from "./source-health";
import { preferenceRank, toSavedSource, type SavedSource } from "./source-quality";
import { getPreferredSource, rememberPlayedSource } from "./stream-memory";
import { useSeekPreview } from "./seek-preview";
import { NextEpisodePrompt } from "./next-episode-prompt";
import type { NextEpisode } from "./next-episode";
import { normalizeCueText, useSubtitleStyle } from "./subtitle-style";
import { SubtitleOverlay } from "./subtitle-overlay";
import { SubtitleCustomizer } from "./subtitle-customizer";

interface CustomPlayerProps {
  title: MediaTitle;
  plan: PlaybackPlan | null;
  season?: number;
  episode?: number;
  providerProgress?: Record<string, ProviderProgress>;
  resolveElapsed?: number;
  expectedRuntimeMinutes?: number;
  backHref?: string;
  onBack?: () => void;
  nextEpisode?: NextEpisode;
  onPlayNext?: () => void;
}

type SettingsPage = "root" | "quality" | "speed" | "sleep" | "audio" | "source" | "network" | "captions" | "torrent" | "picture" | "stats";

const speeds = [0.5, 0.75, 1, 1.25, 1.5, 2];
const sleepOptions = [
  { label: "Off", minutes: 0 },
  { label: "15m", minutes: 15 },
  { label: "30m", minutes: 30 },
  { label: "1h", minutes: 60 },
  { label: "End", minutes: -1 },
];

const shortcuts = [
  { key: "Space / K", action: "Play or pause" },
  { key: "← / J", action: "Back 10 seconds" },
  { key: "→ / L", action: "Forward 10 seconds" },
  { key: "↑ / ↓", action: "Volume up / down" },
  { key: "M", action: "Mute / unmute" },
  { key: "F", action: "Fullscreen" },
  { key: "C", action: "Toggle captions" },
  { key: "Z", action: "Zoom to fill" },
  { key: "S", action: "Save video frame" },
  { key: "Esc", action: "Close panel" },
];

function runtimeMismatchReason(
  durationSeconds: number,
  expectedMinutes: number,
  isSeries: boolean,
): string | null {
  if (!expectedMinutes || expectedMinutes <= 0) return null;
  if (!Number.isFinite(durationSeconds) || durationSeconds <= 0) return null;
  const actualMinutes = durationSeconds / 60;
  if (actualMinutes < 3) return `stream too short (${Math.round(durationSeconds)}s)`;
  const diff = actualMinutes - expectedMinutes;
  const shorterLimit = isSeries ? Math.max(12, expectedMinutes * 0.25) : Math.max(10, expectedMinutes * 0.12);
  const longerLimit = Math.max(25, expectedMinutes * 0.35);
  if ((diff < 0 && -diff > shorterLimit) || (diff > 0 && diff > longerLimit)) {
    return `runtime mismatch (${Math.round(actualMinutes)} min vs ${expectedMinutes} min)`;
  }
  return null;
}

function formatDataSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "0 MB";
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(2)} GB`;
  return `${Math.round(bytes / 1e6)} MB`;
}

function formatTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "0:00";
  const total = Math.floor(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
}

function torrentReleaseSummary(release: TorrentRelease): string {
  const tags: string[] = [];
  if (release.resolution > 0) tags.push(`${release.resolution}p`);
  if (release.remux) tags.push("Remux");
  else if (release.bluray) tags.push("BluRay");
  else if (release.webdl) tags.push("WEB-DL");
  if (release.dv) tags.push("DoVi");
  else if (release.hdr10Plus) tags.push("HDR10+");
  else if (release.hdr) tags.push("HDR");
  if (release.hevc) tags.push("HEVC");
  else if (release.av1) tags.push("AV1");
  else if (release.avc) tags.push("AVC");
  if (release.truehd || release.atmos) tags.push("TrueHD/Atmos");
  else if (release.dtshd) tags.push("DTS-HD");
  if (release.sizeGb && release.sizeGb > 0) tags.push(`${release.sizeGb.toFixed(1)} GB`);
  if (release.seeders && release.seeders > 0) tags.push(`${release.seeders} seeds`);
  return tags.join(" · ") || "Torrent";
}

function torrentReleaseTitle(release: TorrentRelease): string {
  const name = release.filename || "Torrent release";
  return name.replace(/\.(mkv|mp4|m4v|avi|ts|mov|webm)$/i, "");
}

function torrentDirectPlayable(filename: string, release: TorrentRelease): boolean {
  const lower = filename.toLowerCase();
  if (!lower.endsWith(".mp4") && !lower.endsWith(".m4v")) return false;
  return !release.hevc && !release.av1 && !release.dv && !release.truehd && !release.dtshd;
}

export function CustomPlayer({
  title,
  plan,
  season = 1,
  episode = 1,
  providerProgress = {},
  resolveElapsed = 0,
  expectedRuntimeMinutes = 0,
  backHref,
  onBack,
  nextEpisode,
  onPlayNext,
}: CustomPlayerProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const hideTimer = useRef<number | null>(null);
  const sleepTimer = useRef<number | null>(null);
  const toastTimer = useRef<number | null>(null);
  const isSeries = title.kind === "series" || title.id.startsWith("tv-");
  const isAnimeTitle = title.id.startsWith("anime-");
  const episodeKey = isSeries ? `s${season}e${episode}` : "";
  const progressId = title.id;
  const savedProgress = useWatchProgress(progressId, episodeKey);
  const savedResume = savedProgress && savedProgress.currentTime > 5 ? savedProgress.currentTime : 0;
  const [resumeAt, setResumeAt] = useState<number | null>(null);
  const startPosition = resumeAt ?? savedResume;
  const memoryContext = useMemo(
    () => ({ id: title.id, isSeries, season, episode }),
    [title.id, isSeries, season, episode],
  );
  const [preferredSource] = useState<SavedSource | null>(() =>
    getPreferredSource(memoryContext, savedProgress?.source ?? null),
  );
  const [sourceHealthVersion, setSourceHealthVersion] = useState(0);
  useEffect(() => {
    const onChange = () => setSourceHealthVersion((value) => value + 1);
    window.addEventListener(SOURCE_HEALTH_EVENT, onChange);
    return () => window.removeEventListener(SOURCE_HEALTH_EVENT, onChange);
  }, []);
  const resumeTargetRef = useRef(startPosition);
  const failedIdsRef = useRef<Set<string>>(new Set());
  const switchTimesRef = useRef<number[]>([]);
  const rememberedSourceIdsRef = useRef<Set<string>>(new Set());
  const fullscreenPreserveUntilRef = useRef(0);
  const fullscreenRetryCleanupRef = useRef<(() => void) | null>(null);
  const lastProgressBucketRef = useRef("");
  const lastSubtitleIdRef = useRef("off");
  const handleSourceFailedRef = useRef<(reason: string) => void>(() => {});

  const { mode: networkMode, setMode: setNetworkMode, profile } = useNetworkMode();

  const planSources = useMemo(
    () => rankSources(plan?.sources ?? [], { capHeight: profile.maxHeight, preferred: preferredSource }),
    // sourceHealthVersion makes background probe results re-sort the picker.
    [plan, profile.maxHeight, preferredSource, sourceHealthVersion],
  );
  const sharedPlanSubtitles = useMemo(() => {
    const out: SubtitleTrack[] = [];
    const seen = new Set<string>();
    for (const source of planSources) {
      for (const sub of source.subtitles ?? []) {
        if (!sub.url || seen.has(sub.url)) continue;
        seen.add(sub.url);
        out.push(sub);
      }
    }
    return out;
  }, [planSources]);
  const [torrentSource, setTorrentSource] = useState<StreamSource | null>(null);
  const sources = useMemo(
    () => (torrentSource ? [torrentSource, ...planSources] : planSources),
    [torrentSource, planSources],
  );
  const skipSegments = useMemo(() => plan?.skipSegments ?? [], [plan]);
  const [activeSourceId, setActiveSourceId] = useState<string | null>(null);
  const activeSource = useMemo(
    () => (activeSourceId ? sources.find((source) => source.id === activeSourceId) : undefined) ?? sources[0],
    [sources, activeSourceId],
  );
  const sourceIndex = activeSource ? Math.max(0, sources.findIndex((source) => source.id === activeSource.id)) : 0;
  const isLiveBroadcast = Boolean(activeSource?.live);
  const isRemux = activeSource?.timelineOffsetSeconds !== undefined;
  const timelineOffset = activeSource?.timelineOffsetSeconds ?? 0;
  const expectedDuration = expectedRuntimeMinutes > 0 ? expectedRuntimeMinutes * 60 : 0;
  const [resumePlaying, setResumePlaying] = useState(true);
  const embeddedSubs = useMemo<SubtitleTrack[]>(() => {
    const own = activeSource?.subtitles ?? [];
    if (own.length > 0) return own;
    // Torrent sources are created on the fly and inherit the plan's shared
    // provider + OpenSubtitles tracks so captions still work in torrent mode.
    if (torrentSource) return sharedPlanSubtitles;
    return own;
  }, [activeSource, torrentSource, sharedPlanSubtitles]);

  const {
    videoRef,
    qualities,
    activeQuality,
    currentHeight,
    currentBitrateKbps,
    setQuality,
    audioTracks,
    activeAudio,
    setAudioTrack,
    goToLive,
    streamError,
  } = useHlsPlayer(activeSource, {
    networkMode,
    startPosition: isRemux ? 0 : startPosition,
    autoPlay: resumePlaying,
    onSourceFailed: (reason) => handleSourceFailedRef.current(reason),
    onLadder: (maxHeight, maxBitrateKbps) => {
      if (activeSource) recordObservedLadder(activeSource, maxHeight, maxBitrateKbps);
    },
  });

  const sourceKey = activeSource?.id ?? "";
  const [zoomToFill, setZoomToFill] = useState(false);
  const [bakedBarsState, setBakedBarsState] = useState<{ sourceId: string; bars: VideoBars } | null>(null);
  const bakedBars = bakedBarsState && bakedBarsState.sourceId === sourceKey ? bakedBarsState.bars : null;
  const bakedBarsRef = useRef<VideoBars | null>(null);
  const [videoFrame, setVideoFrame] = useState({ width: 0, height: 0 });
  const [viewportSize, setViewportSize] = useState({ width: 0, height: 0 });

  // Detect black bars baked into the source frame (for example a 2.39:1
  // picture letterboxed inside a 1920x1080 encode) so zoom-to-fill can crop
  // them and the stats page can report the actual picture aspect.
  useEffect(() => {
    const updateViewport = () => setViewportSize({ width: window.innerWidth, height: window.innerHeight });
    updateViewport();
    window.addEventListener("resize", updateViewport);
    window.addEventListener("orientationchange", updateViewport);
    return () => {
      window.removeEventListener("resize", updateViewport);
      window.removeEventListener("orientationchange", updateViewport);
    };
  }, []);

  useEffect(() => {
    bakedBarsRef.current = null;
    const video = videoRef.current;
    if (!video) return;
    let samples = 0;
    let timer = 0;
    const updateFrame = () => {
      if (!video.videoWidth || !video.videoHeight) return;
      setVideoFrame((prev) => (
        prev.width === video.videoWidth && prev.height === video.videoHeight
          ? prev
          : { width: video.videoWidth, height: video.videoHeight }
      ));
    };
    const sample = () => {
      if (samples >= 14 || !video.videoWidth) return;
      updateFrame();
      const detected = sampleVideoBars(video);
      if (!detected) return;
      samples += 1;
      const merged = mergeVideoBars(bakedBarsRef.current, detected);
      if (barsAreEqual(bakedBarsRef.current, merged)) {
        if (samples >= 14 && timer) {
          window.clearInterval(timer);
          timer = 0;
        }
        return;
      }
      bakedBarsRef.current = merged;
      setBakedBarsState({ sourceId: sourceKey, bars: merged });
      if (samples >= 14 && timer) {
        window.clearInterval(timer);
        timer = 0;
      }
    };
    video.addEventListener("loadedmetadata", updateFrame);
    video.addEventListener("resize", updateFrame);
    video.addEventListener("loadeddata", sample);
    video.addEventListener("seeked", sample);
    timer = window.setInterval(sample, 2500);
    updateFrame();
    sample();
    return () => {
      if (timer) window.clearInterval(timer);
      video.removeEventListener("loadedmetadata", updateFrame);
      video.removeEventListener("resize", updateFrame);
      video.removeEventListener("loadeddata", sample);
      video.removeEventListener("seeked", sample);
    };
  }, [sourceKey, activeSource?.url, videoRef]);

  const zoomFillTransform = useMemo(() => {
    if (!zoomToFill || !bakedBars || !hasBakedBars(bakedBars)) return null;
    if (videoFrame.width <= 0 || videoFrame.height <= 0 || viewportSize.width <= 0 || viewportSize.height <= 0) return null;
    return computeZoomFillTransform(
      videoFrame.width,
      videoFrame.height,
      viewportSize.width,
      viewportSize.height,
      bakedBars,
    );
  }, [zoomToFill, bakedBars, videoFrame, viewportSize]);

  const [playing, setPlaying] = useState(false);
  const [buffering, setBuffering] = useState(false);
  const [mediaReady, setMediaReady] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [scrubTime, setScrubTime] = useState<number | null>(null);
  const pendingSeekRef = useRef<number | null>(null);
  const scrubbingRef = useRef(false);
  const [duration, setDuration] = useState(0);
  const [buffered, setBuffered] = useState(0);
  const [volume, setVolume] = useState(1);
  const [muted, setMuted] = useState(false);
  const [playbackRate, setPlaybackRate] = useState(1);
  const [brightness, setBrightness] = useState(100);
  const [picturePreset, setPicturePreset] = useState<PicturePreset>("standard");
  const [ambientLight, setAmbientLight] = useState(false);
  const [loop, setLoop] = useState(false);
  const [customSpeed, setCustomSpeed] = useState(1);
  const [customSleep, setCustomSleep] = useState(45);
  const { boosted, toggleBoost, audioDelayMs, setAudioDelayMs } = useAudioControls(videoRef);
  useAmbientLight(videoRef, containerRef, ambientLight, activeSource?.id);
  const [sleepChoice, setSleepChoice] = useState(0); // 0 = off, >0 = mins, -1 = end of title
  const [fullscreen, setFullscreen] = useState(false);
  const [controlsVisible, setControlsVisible] = useState(true);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsPage, setSettingsPage] = useState<SettingsPage>("root");
  const [subtitleTab, setSubtitleTab] = useState<"tracks" | "style">("tracks");
  const { style: subtitleStyle, update: updateSubtitleStyle, reset: resetSubtitleStyle } = useSubtitleStyle();
  const [activeCueLines, setActiveCueLines] = useState<string[]>([]);
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [hoverTime, setHoverTime] = useState<{ x: number; time: number } | null>(null);
  const [autoNext, toggleAutoNext] = usePlayerToggle("auto-next", true);
  const [nextPrompt, setNextPrompt] = useState(false);
  const advanceEpisode = useCallback(() => {
    setNextPrompt(false);
    onPlayNext?.();
  }, [onPlayNext]);
  const [seekPreviews, toggleSeekPreviews] = usePlayerToggle("seek-previews", true);
  const [sdrToneMap, toggleSdrToneMap] = usePlayerToggle("sdr-tone-map", false);
  const toneMapSupported = typeof CSS !== "undefined" && CSS.supports("dynamic-range-limit", "standard");
  const seekThumbnail = useSeekPreview(videoRef, activeSource, hoverTime?.time ?? null, timelineOffset, seekPreviews);
  const sourceAttempt = useRef({ id: "", start: 0, started: false, waitingSince: 0, resumeAt: 0, failed: false });
  useEffect(() => {
    sourceAttempt.current = {
      id: activeSource?.id ?? "",
      start: performance.now(),
      started: false,
      waitingSince: 0,
      resumeAt: resumeTargetRef.current,
      failed: false,
    };
  }, [activeSource?.id]);
  useEffect(() => {
    const onVisibility = () => {
      if (document.hidden) sourceAttempt.current.waitingSince = 0;
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);
  const [dragActive, setDragActive] = useState(false);
  const [customSub, setCustomSub] = useState<SubtitleTrack | null>(null);
  const [selectedSubtitleId, setSelectedSubtitleId] = useState("auto");
  const [subtitlePref, setSubtitlePref] = useState<{ language?: string; label?: string } | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  const [allFailed, setAllFailed] = useState<string | null>(null);
  const [torrentd, setTorrentd] = useState<TorrentdHealth | null>(null);
  const [torrentdChecked, setTorrentdChecked] = useState(false);
  const [torrentReleases, setTorrentReleases] = useState<TorrentRelease[]>([]);
  const [torrentProvider, setTorrentProvider] = useState<string>("all");
  const [torrentSearchState, setTorrentSearchState] = useState<"idle" | "loading" | "ready" | "error">("idle");
  const [torrentSearchError, setTorrentSearchError] = useState<string | null>(null);
  const [torrentRefreshKey, setTorrentRefreshKey] = useState(0);
  const [torrentSession, setTorrentSession] = useState<TorrentSession | null>(null);
  const [torrentRemux, setTorrentRemux] = useState<RemuxInfo | null>(null);
  const [torrentBusy, setTorrentBusy] = useState(false);
  const [torrentBusyLabel, setTorrentBusyLabel] = useState("Waiting for torrent metadata");
  const [torrentError, setTorrentError] = useState<string | null>(null);
  const torrentCleanupRef = useRef<{ sessionId?: string; remuxId?: string; hevc?: boolean }>({});
  const remuxRequestRef = useRef<AbortController | null>(null);
  const [remuxSeekTarget, setRemuxSeekTarget] = useState<number | null>(null);
  const mountedRef = useRef(false);

  // Until the user touches captions, prefer English when the source provides
  // one (provider tracks, OpenSubtitles, or AniLight/Anikoto/AniDap captions).
  const autoSubtitleId = useMemo(() => {
    const english = embeddedSubs.find((sub) => {
      const lang = (sub.language || "").trim();
      return /^(en|eng)(\b|$)/i.test(lang) || /^english/i.test(lang) || /english/i.test(sub.label || "");
    });
    return english ? `embedded:${english.id}` : "off";
  }, [embeddedSubs]);
  const subtitleStillAvailable =
    selectedSubtitleId === "auto" ||
    selectedSubtitleId === "off" ||
    (selectedSubtitleId === "custom"
      ? Boolean(customSub)
      : embeddedSubs.some((sub) => `embedded:${sub.id}` === selectedSubtitleId));
  // When switching sources (or Sub/Dub variants) keep the same subtitle language
  // selected by matching the stored language/label preference on the new source.
  const remappedSubtitleId = useMemo(() => {
    if (subtitleStillAvailable || !subtitlePref) return null;
    const lang = subtitlePref.language?.toLowerCase();
    if (lang) {
      const byLang = embeddedSubs.find((sub) => (sub.language || "").toLowerCase() === lang);
      if (byLang) return `embedded:${byLang.id}`;
    }
    const label = subtitlePref.label?.toLowerCase();
    if (label) {
      const byLabel = embeddedSubs.find((sub) => (sub.label || "").toLowerCase() === label);
      if (byLabel) return `embedded:${byLabel.id}`;
    }
    return null;
  }, [subtitleStillAvailable, subtitlePref, embeddedSubs]);
  const effectiveSubtitleId =
    selectedSubtitleId === "auto"
      ? autoSubtitleId
      : subtitleStillAvailable
        ? selectedSubtitleId
        : (remappedSubtitleId ?? "off");
  const captionsOn = effectiveSubtitleId !== "off";

  const showToast = useCallback((message: string) => {
    setToast(message);
    if (toastTimer.current) window.clearTimeout(toastTimer.current);
    toastTimer.current = window.setTimeout(() => setToast(null), 5000);
  }, []);

  const captureFrame = useCallback(async () => {
    try { await saveVideoFrame(videoRef.current, title.title); showToast("Screenshot saved"); }
    catch { showToast("This video frame could not be captured."); }
  }, [videoRef, title.title, showToast]);

  const markFullscreenPreserve = useCallback(() => {
    if (typeof document === "undefined" || !containerRef.current) return;
    if (document.fullscreenElement === containerRef.current) {
      fullscreenPreserveUntilRef.current = performance.now() + 2500;
    }
  }, []);

  const restoreFullscreen = useCallback(() => {
    if (typeof document === "undefined") return;
    const el = containerRef.current;
    if (!el || document.fullscreenElement === el) return;
    const until = fullscreenPreserveUntilRef.current;
    if (performance.now() > until || typeof el.requestFullscreen !== "function") return;
    void el.requestFullscreen().catch(() => {
      if (performance.now() > until || document.fullscreenElement === el) return;
      // Re-entering fullscreen needs a user gesture in most browsers. Arm one
      // retry on the next interaction during the short source-switch window.
      fullscreenRetryCleanupRef.current?.();
      const retry = () => {
        fullscreenRetryCleanupRef.current?.();
        if (performance.now() <= until && document.fullscreenElement !== el) {
          void el.requestFullscreen().catch(() => {});
        }
      };
      const onKey = (event: KeyboardEvent) => {
        if (event.key === "Escape") {
          fullscreenRetryCleanupRef.current?.();
          return;
        }
        retry();
      };
      const timer = window.setTimeout(() => fullscreenRetryCleanupRef.current?.(), Math.max(0, until - performance.now()));
      const cleanup = () => {
        window.removeEventListener("pointerdown", retry, true);
        window.removeEventListener("keydown", onKey, true);
        window.clearTimeout(timer);
        if (fullscreenRetryCleanupRef.current === cleanup) fullscreenRetryCleanupRef.current = null;
      };
      fullscreenRetryCleanupRef.current = cleanup;
      window.addEventListener("pointerdown", retry, { capture: true, once: true });
      window.addEventListener("keydown", onKey, { capture: true, once: true });
    });
  }, []);

  useEffect(() => {
    restoreFullscreen();
  }, [activeSourceId, restoreFullscreen]);

  const handleSourceFailed = useCallback((reason: string) => {
    const current = activeSource;
    if (!current) return;
    const lower = reason.toLowerCase();
    const contentFailure = lower.includes("runtime mismatch") || lower.includes("stream too short");
    // Losing connectivity is not evidence that this source is bad. The HLS
    // hook already waits for the online event; keep this as a guard for native
    // playback failures that race an offline transition.
    if (!contentFailure && typeof navigator !== "undefined" && navigator.onLine === false) {
      showToast("Connection lost. Retrying this source when you're back online…");
      return;
    }
    const attempt = sourceAttempt.current;
    if (attempt.id === current.id && attempt.failed) return;
    if (attempt.id === current.id) attempt.failed = true;

    // Preserve the last real playback position. If this source failed before
    // producing playback (startup error, runtime mismatch), keep the position
    // we were trying to resume at instead of falling back to zero.
    const position =
      attempt.id === current.id && attempt.started && videoRef.current
        ? (videoRef.current.currentTime ?? 0) + timelineOffset
        : resumeTargetRef.current;
    resumeTargetRef.current = position;

    failedIdsRef.current.add(current.id);
    if (!contentFailure) {
      if (lower.includes("stall")) {
        // The hook gave the stream one in-place recovery attempt before
        // reporting a stall, so this is solid evidence plus a cooldown.
        recordSourceOutcome(current, "stall", { milliseconds: 10_000 });
        recordSourceOutcome(current, "failure");
      } else {
        recordSourceOutcome(current, "failure");
      }
    }
    setResumeAt(position);
    setResumePlaying(true);

    const now = Date.now();
    const recentSwitches = switchTimesRef.current.filter((at) => now - at < 10 * 60 * 1000);
    switchTimesRef.current = recentSwitches;
    if (recentSwitches.length >= 3) {
      setAllFailed("Several sources failed");
      return;
    }

    const available = sources.filter((source) => !failedIdsRef.current.has(source.id));
    if (available.length === 0) {
      setAllFailed("No playable sources available");
      return;
    }

    // Re-rank from live evidence and cooldowns. No remembered preference is
    // applied here so a failed provider is not immediately pulled back in.
    const ordered = rankSources(available, { capHeight: profile.maxHeight, preferred: null });
    const next = ordered[0];
    if (!next) {
      setAllFailed("No playable sources available");
      return;
    }

    recentSwitches.push(now);
    switchTimesRef.current = recentSwitches;
    markFullscreenPreserve();
    lastProgressBucketRef.current = "";
    setAllFailed(null);
    setActiveSourceId(next.id);
    showToast(`"${current.label}" failed (${reason}). Trying "${next.label}"…`);
  }, [activeSource, sources, profile.maxHeight, videoRef, showToast, timelineOffset, markFullscreenPreserve]);

  useEffect(() => {
    handleSourceFailedRef.current = handleSourceFailed;
  }, [handleSourceFailed]);

  // Torrentd detection + free release search (movies/TV; anime uses AniLight).
  useEffect(() => {
    if (isAnimeTitle) return;
    let cancelled = false;
    const controller = new AbortController();
    const init = async () => {
      const health = await detectTorrentd();
      if (cancelled) return;
      setTorrentd(health);
      setTorrentdChecked(true);
      if (!health) {
        setTorrentReleases([]);
        setTorrentSearchState("idle");
        return;
      }
      setTorrentSearchState("loading");
      try {
        const result = await searchTorrentReleases(title.id, {
          title: title.title,
          year: title.year,
          season: isSeries ? season : undefined,
          episode: isSeries ? episode : undefined,
          limit: 40,
          signal: controller.signal,
        });
        if (cancelled) return;
        setTorrentReleases(result.releases);
        setTorrentSearchError(null);
        setTorrentSearchState("ready");
      } catch (err) {
        if (cancelled) return;
        setTorrentSearchState("error");
        setTorrentSearchError(err instanceof Error ? err.message : "Torrent search failed");
      }
    };
    void init();
    return () => {
      cancelled = true;
      controller.abort();
    };
  }, [title.id, isSeries, season, episode, isAnimeTitle, torrentRefreshKey]);

  // Poll the open torrent session for speed/progress/peers.
  useEffect(() => {
    const id = torrentSession?.id;
    if (!id) return;
    let cancelled = false;
    const poll = async () => {
      try {
        const latest = await fetchTorrent(id);
        if (!cancelled) setTorrentSession(latest);
      } catch {
        // Session may have been stopped by another tab or daemon shutdown.
      }
    };
    const timer = window.setInterval(() => void poll(), 1200);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [torrentSession?.id]);

  useEffect(() => {
    const id = torrentRemux?.id;
    if (!id) return;
    let cancelled = false;
    const poll = async () => {
      try {
        const status = await fetchRemuxStatus(id);
        if (!cancelled) setTorrentRemux(status);
      } catch {
        // The daemon may have stopped this session.
      }
    };
    const timer = window.setInterval(() => void poll(), 1200);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [torrentRemux?.id]);

  // Stop local torrent/remux work when leaving the player.
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      remuxRequestRef.current?.abort();
      const cleanup = torrentCleanupRef.current;
      torrentCleanupRef.current = {};
      if (cleanup.remuxId) void deleteRemux(cleanup.remuxId);
      if (cleanup.sessionId) void deleteTorrent(cleanup.sessionId);
    };
  }, []);

  const playTorrentRelease = useCallback(async (release: TorrentRelease) => {
    if (torrentBusy || remuxRequestRef.current) return;
    const switchPosition = Math.max(0, Math.min(
      mediaReady ? (videoRef.current?.currentTime ?? 0) + timelineOffset : savedResume,
      expectedDuration > 0 ? Math.max(0, expectedDuration - 1) : Infinity,
    ));
    setTorrentBusy(true);
    setTorrentBusyLabel("Waiting for torrent metadata");
    setTorrentError(null);
    setTorrentSearchError(null);
    const previous = torrentCleanupRef.current;
    const controller = new AbortController();
    remuxRequestRef.current = controller;
    let openedSession: string | undefined;
    let progressTimer: number | null = null;
    try {
      const trackers = Array.from(new Set([
        ...(release.trackers ?? []),
        ...DEFAULT_TORRENT_TRACKERS,
      ])).slice(0, 64);
      const session = await openTorrent({
        infohash: release.infoHash,
        fileIdx: release.fileIdx,
        title: release.filename,
        trackers,
      });
      openedSession = session.id;
      if (controller.signal.aborted || !mountedRef.current) return;
      const selected = session.files.find((file) => file.index === session.selectedFile);
      const filename = selected?.name || release.filename || session.name;
      const summary = torrentReleaseSummary(release);
      const quality = release.resolution > 0 ? `${release.resolution}p` : "Torrent";
      let remux: RemuxInfo | null = null;
      let source: StreamSource;
      if (torrentDirectPlayable(filename, release)) {
        source = {
          id: `torrent-${session.id}`,
          label: `Torrent · ${summary} · direct`,
          type: "mp4",
          url: torrentStreamUrl(session.id, session.selectedFile),
          quality,
          subtitles: sharedPlanSubtitles,
        };
      } else {
        setTorrentBusyLabel("Starting local ffmpeg remux");
        showToast("Preparing browser remux with local ffmpeg…");
        progressTimer = window.setInterval(() => {
          void fetchTorrent(session.id).then((latest) => {
            if (controller.signal.aborted || !mountedRef.current) return;
            setTorrentSession(latest);
            const mb = (latest.status.bytesCompleted / 1e6).toFixed(1);
            const speed = (latest.status.downloadRate / 1e6).toFixed(2);
            setTorrentBusyLabel(
              latest.status.peers > 0
                ? `Buffering torrent for remux · ${mb} MB · ${speed} MB/s · ${latest.status.peers} peers`
                : `Looking for torrent peers · ${mb} MB downloaded`,
            );
          }).catch(() => {});
        }, 1200);
        remux = await createRemux({
          torrentId: session.id,
          fileIdx: session.selectedFile,
          hevc: release.hevc,
          startSeconds: switchPosition,
        }, undefined, controller.signal);
        if (progressTimer !== null) {
          window.clearInterval(progressTimer);
          progressTimer = null;
        }
        if (controller.signal.aborted || !mountedRef.current) {
          void deleteRemux(remux.id);
          return;
        }
        source = {
          id: `torrent-${session.id}-${remux.id}`,
          label: `Torrent · ${summary} · remux`,
          type: "hls",
          url: remux.url,
          quality,
          skipRuntimeCheck: true,
          timelineOffsetSeconds: remux.startSeconds,
          subtitles: sharedPlanSubtitles,
        };
      }
      markFullscreenPreserve();
      resumeTargetRef.current = switchPosition;
      torrentCleanupRef.current = { sessionId: session.id, remuxId: remux?.id, hevc: release.hevc };
      setTorrentSession(session);
      setTorrentRemux(remux);
      setTorrentSource(source);
      setResumePlaying(true);
      openedSession = undefined;
      if (previous.remuxId && previous.remuxId !== remux?.id) void deleteRemux(previous.remuxId);
      if (previous.sessionId && previous.sessionId !== session.id) void deleteTorrent(previous.sessionId);
      pendingSeekRef.current = null;
      setResumeAt(switchPosition);
      setCurrentTime(switchPosition);
      setBuffered(switchPosition);
      setMediaReady(false);
      failedIdsRef.current.clear();
      switchTimesRef.current = [];
      setAllFailed(null);
      setActiveSourceId(source.id);
      setSettingsOpen(false);
      setSettingsPage("root");
      showToast(`Playing local torrent · ${release.filename}`);
    } catch (err) {
      if (controller.signal.aborted) return;
      const message = err instanceof Error ? err.message : "Could not open torrent";
      setTorrentError(message);
      showToast(`Torrent failed · ${message}`);
    } finally {
      if (progressTimer !== null) window.clearInterval(progressTimer);
      if (openedSession && openedSession !== torrentCleanupRef.current.sessionId) void deleteTorrent(openedSession);
      if (remuxRequestRef.current === controller) remuxRequestRef.current = null;
      if (mountedRef.current) setTorrentBusy(false);
    }
  }, [torrentBusy, videoRef, showToast, mediaReady, savedResume, timelineOffset, expectedDuration, markFullscreenPreserve]);

  const stopTorrent = useCallback(() => {
    remuxRequestRef.current?.abort();
    remuxRequestRef.current = null;
    const cleanup = torrentCleanupRef.current;
    torrentCleanupRef.current = {};
    if (cleanup.remuxId) void deleteRemux(cleanup.remuxId);
    if (cleanup.sessionId) void deleteTorrent(cleanup.sessionId);
    setTorrentBusy(false);
    setTorrentError(null);
    setTorrentRemux(null);
    setTorrentSession(null);
    if (torrentSource) {
      setTorrentSource(null);
      setActiveSourceId(planSources[0]?.id ?? null);
    }
    showToast("Torrent stopped");
  }, [torrentSource, planSources, showToast]);

  const torrentFileIndex = torrentSession?.selectedFile;
  const restartRemux = useCallback(async (target: number, playAfterSeek?: boolean) => {
    const previous = torrentCleanupRef.current;
    if (!previous.sessionId || !previous.remuxId || !torrentSource || remuxRequestRef.current) return;
    const controller = new AbortController();
    remuxRequestRef.current = controller;
    const video = videoRef.current;
    const wasPlaying = video && !video.paused;
    video?.pause();
    setRemuxSeekTarget(target);
    try {
      const remux = await createRemux({
        torrentId: previous.sessionId,
        fileIdx: torrentFileIndex,
        hevc: previous.hevc,
        startSeconds: target,
      }, undefined, controller.signal);
      if (controller.signal.aborted || !mountedRef.current || torrentCleanupRef.current.remuxId !== previous.remuxId) {
        void deleteRemux(remux.id);
        return;
      }
      torrentCleanupRef.current = { ...previous, remuxId: remux.id };
      const nextSourceId = `torrent-${remux.torrentId}-${remux.id}`;
      markFullscreenPreserve();
      resumeTargetRef.current = remux.startSeconds;
      setTorrentRemux(remux);
      setResumePlaying(playAfterSeek ?? Boolean(wasPlaying));
      setTorrentSource({ ...torrentSource, id: nextSourceId, url: remux.url, timelineOffsetSeconds: remux.startSeconds });
      setActiveSourceId(nextSourceId);
      setResumeAt(remux.startSeconds);
      setCurrentTime(remux.startSeconds);
      setBuffered(remux.startSeconds);
      setMediaReady(false);
      setBuffering(true);
      pendingSeekRef.current = null;
      setAllFailed(null);
      void deleteRemux(previous.remuxId);
    } catch (err) {
      if (!controller.signal.aborted) {
        showToast(`Seek failed · ${err instanceof Error ? err.message : "Could not start remux"}`);
        if (wasPlaying) void video?.play().catch(() => {});
      }
    } finally {
      if (remuxRequestRef.current === controller) remuxRequestRef.current = null;
      if (mountedRef.current) setRemuxSeekTarget(null);
    }
  }, [torrentFileIndex, torrentSource, showToast, videoRef, markFullscreenPreserve]);

  const selectSource = useCallback((index: number) => {
    const source = sources[index];
    if (!source || source.id === activeSource?.id || remuxRequestRef.current) return;
    const attempt = sourceAttempt.current;
    const position =
      attempt.id === activeSource?.id && attempt.started && videoRef.current
        ? (videoRef.current.currentTime ?? 0) + timelineOffset
        : resumeTargetRef.current;
    if (source.timelineOffsetSeconds !== undefined) {
      void restartRemux(position, true);
      return;
    }
    // An explicit selection is a manual retry: clear its cooldown and give
    // automatic failover a fresh switch budget.
    clearSourceCooldown(source);
    resumeTargetRef.current = position;
    markFullscreenPreserve();
    lastProgressBucketRef.current = "";
    setResumeAt(position);
    setResumePlaying(true);
    failedIdsRef.current.delete(source.id);
    switchTimesRef.current = [];
    setAllFailed(null);
    setMediaReady(false);
    setActiveSourceId(source.id);
  }, [sources, activeSource?.id, videoRef, timelineOffset, restartRemux, markFullscreenPreserve]);

  const chooseSubtitle = useCallback((id: string) => {
    setSelectedSubtitleId(id);
    if (id.startsWith("embedded:")) {
      const picked = embeddedSubs.find((sub) => `embedded:${sub.id}` === id);
      setSubtitlePref(picked ? { language: picked.language, label: picked.label } : null);
    } else {
      setSubtitlePref(null);
    }
    if (id !== "off") lastSubtitleIdRef.current = id;
  }, [embeddedSubs]);

  const toggleCaptions = useCallback(() => {
    if (effectiveSubtitleId !== "off") {
      setSelectedSubtitleId("off");
      return;
    }
    const options = [
      ...embeddedSubs.map((sub) => `embedded:${sub.id}`),
      ...(customSub ? ["custom"] : []),
    ];
    if (options.length === 0) {
      fileInputRef.current?.click();
      return;
    }
    const last = lastSubtitleIdRef.current;
    const preferred =
      options.includes(last)
        ? last
        : embeddedSubs.find((sub) => /english/i.test(sub.label) || /^en\b/i.test(sub.language))
          ? `embedded:${embeddedSubs.find((sub) => /english/i.test(sub.label) || /^en\b/i.test(sub.language))!.id}`
          : options[0];
    chooseSubtitle(preferred);
  }, [effectiveSubtitleId, embeddedSubs, customSub, chooseSubtitle]);

  // Keep textTracks hidden so we can render our own custom-styled SubtitleOverlay
  // with crisp fonts, shadow/backdrop control, timing offset, and smooth lift above controls.
  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    const order = [
      ...embeddedSubs.map((sub) => `embedded:${sub.id}`),
      ...(customSub ? ["custom"] : []),
    ];
    const targetIndex = order.indexOf(effectiveSubtitleId);
    const tracks = video.textTracks;
    let activeTrack: TextTrack | null = null;
    for (let i = 0; i < tracks.length; i += 1) {
      const mode = i === targetIndex ? "hidden" : "disabled";
      if (tracks[i].mode !== mode) tracks[i].mode = mode;
      if (i === targetIndex) activeTrack = tracks[i];
    }

    const syncCues = () => {
      if (!activeTrack) {
        setActiveCueLines([]);
        return;
      }
      const cues = activeTrack.cues;
      if (!cues || cues.length === 0) {
        const active = activeTrack.activeCues;
        const lines: string[] = [];
        if (active) {
          for (let i = 0; i < active.length; i += 1) {
            const text = normalizeCueText((active[i] as VTTCue).text ?? "");
            if (text) lines.push(text);
          }
        }
        setActiveCueLines(lines);
        return;
      }
      const t = Math.max(0, video.currentTime - subtitleStyle.delay);
      const lines: string[] = [];
      for (let i = 0; i < cues.length; i += 1) {
        const cue = cues[i] as VTTCue;
        if (t >= cue.startTime && t <= cue.endTime) {
          const text = normalizeCueText(cue.text ?? "");
          if (text) lines.push(text);
        }
      }
      setActiveCueLines((prev) => (prev.length === lines.length && prev.every((v, idx) => v === lines[idx]) ? prev : lines));
    };

    syncCues();
    if (!activeTrack) return;
    activeTrack.addEventListener("cuechange", syncCues);
    video.addEventListener("timeupdate", syncCues);
    video.addEventListener("seeked", syncCues);
    return () => {
      activeTrack?.removeEventListener("cuechange", syncCues);
      video.removeEventListener("timeupdate", syncCues);
      video.removeEventListener("seeked", syncCues);
    };
  }, [effectiveSubtitleId, embeddedSubs, customSub, activeSource?.id, subtitleStyle.delay, videoRef]);

  const activeSkip = useMemo(() => {
    const ms = currentTime * 1000;
    return skipSegments.find((seg) => ms >= seg.startMs && ms < seg.endMs - 500);
  }, [currentTime, skipSegments]);

  const activeQualityLabel = useMemo(() => {
    if (activeQuality !== -1) {
      return qualities.find((q) => q.index === activeQuality)?.label ?? "Auto";
    }
    const parts = ["Auto"];
    if (currentHeight) parts.push(`${currentHeight}p`);
    if (currentBitrateKbps) parts.push(`${(currentBitrateKbps / 1000).toFixed(1)} Mbps`);
    return parts.length > 1 ? parts.join(" · ") : "Auto";
  }, [activeQuality, qualities, currentHeight, currentBitrateKbps]);

  const selectedSubtitleLabel = useMemo(() => {
    if (effectiveSubtitleId === "off") return "Off";
    if (effectiveSubtitleId === "custom") return customSub?.label ?? "Custom";
    const embedded = embeddedSubs.find((sub) => `embedded:${sub.id}` === effectiveSubtitleId);
    return embedded?.label ?? "Off";
  }, [effectiveSubtitleId, embeddedSubs, customSub]);

  const wakeControls = useCallback(() => {
    setControlsVisible(true);
    if (hideTimer.current) window.clearTimeout(hideTimer.current);
    hideTimer.current = window.setTimeout(() => {
      if (playing && !settingsOpen && !shortcutsOpen) setControlsVisible(false);
    }, 2800);
  }, [playing, settingsOpen, shortcutsOpen]);

  const togglePlay = useCallback(() => {
    const video = videoRef.current;
    if (!video || !activeSource || remuxRequestRef.current) return;
    if (video.paused) {
      if (isRemux && torrentRemux && video.currentTime < torrentRemux.retainedStart) {
        void restartRemux(timelineOffset + video.currentTime, true);
      } else {
        void video.play().catch(() => {});
      }
    } else {
      video.pause();
    }
    wakeControls();
  }, [videoRef, wakeControls, activeSource, isRemux, torrentRemux, restartRemux, timelineOffset]);

  const commitSeek = useCallback((target: number) => {
    const video = videoRef.current;
    if (!video || remuxRequestRef.current) return;
    // Live broadcasts have a live-edge bar instead of a seekbar.
    if (activeSource?.live) return;
    const localDuration = Number.isFinite(video.duration) && video.duration > 0 ? video.duration : 0;
    const cap = isRemux ? (expectedDuration || Math.max(duration, timelineOffset + localDuration)) : localDuration;
    const clamped = Math.max(0, Math.min(target, cap > 0 ? Math.max(0, cap - 0.05) : target));
    const localTarget = clamped - timelineOffset;
    if (isRemux && (!torrentRemux || localTarget < torrentRemux.retainedStart ||
      localTarget >= Math.min(torrentRemux.generatedEnd, localDuration))) {
      void restartRemux(clamped);
    } else {
      pendingSeekRef.current = clamped;
      setCurrentTime(clamped);
      video.currentTime = localTarget;
    }
    wakeControls();
  }, [videoRef, wakeControls, activeSource, isRemux, expectedDuration, duration, timelineOffset, torrentRemux, restartRemux]);

  const seekBy = useCallback((delta: number) => {
    const video = videoRef.current;
    if (!video || !activeSource) return;
    if (activeSource.live) {
      // Forward skip on a live stream jumps back to the live edge.
      if (delta > 0) {
        goToLive();
        wakeControls();
      }
      return;
    }
    const base = pendingSeekRef.current ?? (timelineOffset + video.currentTime);
    commitSeek(base + delta);
  }, [videoRef, activeSource, commitSeek, timelineOffset, goToLive, wakeControls]);

  const toggleMute = useCallback(() => {
    const video = videoRef.current;
    if (!video) return;
    video.muted = !video.muted;
    setMuted(video.muted);
  }, [videoRef]);

  const toggleFullscreen = useCallback(async () => {
    if (!containerRef.current) return;
    fullscreenPreserveUntilRef.current = 0;
    fullscreenRetryCleanupRef.current?.();
    if (!document.fullscreenElement) {
      await containerRef.current.requestFullscreen();
    } else {
      await document.exitFullscreen();
    }
  }, []);

  const togglePiP = useCallback(async () => {
    const video = videoRef.current;
    if (!video || !document.pictureInPictureEnabled) return;
    if (document.pictureInPictureElement) {
      await document.exitPictureInPicture();
    } else {
      await video.requestPictureInPicture();
    }
  }, [videoRef]);

  const changeSpeed = (rate: number) => {
    const video = videoRef.current;
    if (!video) return;
    video.playbackRate = rate;
    setPlaybackRate(rate);
  };

  const applySleepTimer = (minutes: number) => {
    setSleepChoice(minutes);
    if (minutes === -1) setLoop(false);
    if (sleepTimer.current) {
      window.clearTimeout(sleepTimer.current);
      sleepTimer.current = null;
    }
    if (minutes > 0) {
      sleepTimer.current = window.setTimeout(() => {
        videoRef.current?.pause();
        setSleepChoice(0);
      }, minutes * 60 * 1000);
    }
  };

  const loadSubtitleFile = (file: File) => {
    if (!/\.(vtt|srt)$/i.test(file.name)) return;
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result !== "string") return;
      if (customSub?.url.startsWith("blob:")) URL.revokeObjectURL(customSub.url);
      const url = srtToVttBlobUrl(reader.result, file.name);
      setCustomSub({ id: "local-sub", label: file.name, language: "en", url, format: "vtt" });
      chooseSubtitle("custom");
    };
    reader.readAsText(file);
  };

  const handleFileInput = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    if (file) loadSubtitleFile(file);
    event.target.value = "";
  };

  const handleDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault();
    setDragActive(false);
    const file = event.dataTransfer.files?.[0];
    if (file) loadSubtitleFile(file);
  };

  useEffect(() => {
    // Escape is an explicit request to leave fullscreen; never re-enter it.
    const onEscape = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      fullscreenPreserveUntilRef.current = 0;
      fullscreenRetryCleanupRef.current?.();
    };
    window.addEventListener("keydown", onEscape, true);
    return () => window.removeEventListener("keydown", onEscape, true);
  }, []);

  useEffect(() => {
    const onFsChange = () => {
      const active = Boolean(document.fullscreenElement);
      setFullscreen(active);
      // A source switch can make some browsers drop fullscreen while the media
      // pipeline is replaced. Re-enter on the stable player container if it
      // happens during the short failover window.
      if (!active) restoreFullscreen();
    };
    document.addEventListener("fullscreenchange", onFsChange);
    return () => {
      document.removeEventListener("fullscreenchange", onFsChange);
      fullscreenRetryCleanupRef.current?.();
    };
  }, [restoreFullscreen]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (event.metaKey || event.ctrlKey || event.altKey || (target && (["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName) || target.isContentEditable))) return;

      switch (event.key.toLowerCase()) {
        case " ":
        case "k":
          event.preventDefault();
          togglePlay();
          break;
        case "j":
        case "arrowleft":
          event.preventDefault();
          seekBy(-10);
          break;
        case "l":
        case "arrowright":
          event.preventDefault();
          seekBy(10);
          break;
        case "arrowup":
        case "arrowdown": {
          event.preventDefault();
          const video = videoRef.current;
          const delta = event.key.toLowerCase() === "arrowup" ? 0.05 : -0.05;
          const current = video ? video.volume : volume;
          const next = Math.min(1, Math.max(0, Math.round((current + delta) * 100) / 100));
          setVolume(next);
          setMuted(next === 0);
          if (video) {
            video.volume = next;
            video.muted = next === 0;
          }
          showToast(`Volume ${Math.round(next * 100)}%`);
          wakeControls();
          break;
        }
        case "m":
          toggleMute();
          break;
        case "f":
          void toggleFullscreen();
          break;
        case "c":
          toggleCaptions();
          break;
        case "z":
          setZoomToFill((value) => !value);
          break;
        case "s":
          void captureFrame();
          break;
        case "escape":
          setSettingsOpen(false);
          setSettingsPage("root");
          setShortcutsOpen(false);
          break;
        default:
          break;
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [togglePlay, seekBy, toggleMute, toggleFullscreen, toggleCaptions, captureFrame, volume, showToast, wakeControls, videoRef]);

  useEffect(() => {
    const artwork = title.images?.backdrop || title.artwork || title.poster || "";
    if (!artwork || duration <= 0 || currentTime < 10) return;
    const rounded = Math.floor(currentTime / 5) * 5;
    if (rounded <= 0) return;
    // timeupdate fires several times per second; persist resume state once per
    // 5-second bucket instead of rewriting localStorage on every tick.
    const bucketKey = `${progressId}:${episodeKey}:${Math.round(duration)}:${rounded}`;
    if (lastProgressBucketRef.current === bucketKey) return;
    lastProgressBucketRef.current = bucketKey;
    saveWatchProgress({
      id: progressId,
      title: title.title,
      kind: title.kind,
      artwork,
      currentTime,
      duration,
      episodeKey,
      season: isSeries ? season : undefined,
      episode: isSeries ? episode : undefined,
      source: activeSource && !activeSource.id.startsWith("torrent-") ? toSavedSource(activeSource) : undefined,
    });
  }, [currentTime, duration, title.id, title.title, title.kind, title.artwork, title.poster, title.images, progressId, episodeKey, isSeries, season, episode, activeSource]);

  useEffect(() => {
    return () => {
      if (hideTimer.current) window.clearTimeout(hideTimer.current);
      if (sleepTimer.current) window.clearTimeout(sleepTimer.current);
      if (toastTimer.current) window.clearTimeout(toastTimer.current);
      if (customSub?.url.startsWith("blob:")) URL.revokeObjectURL(customSub.url);
    };
  }, [customSub]);

  const showSavedPosition = !isRemux && !mediaReady && savedProgress !== null;
  const displayDuration = isRemux && expectedDuration > 0 ? expectedDuration : showSavedPosition && savedProgress ? savedProgress.duration : duration;
  const rawDisplayTime = remuxSeekTarget ?? scrubTime ?? (showSavedPosition ? savedResume : currentTime);
  const displayTime = displayDuration > 0 ? Math.min(rawDisplayTime, displayDuration) : rawDisplayTime;
  const progress = displayDuration > 0 ? Math.min(100, (displayTime / displayDuration) * 100) : 0;
  const bufferPct = displayDuration > 0 ? Math.min(100, (buffered / displayDuration) * 100) : 0;
  const isLiveSports = title.id.startsWith("sports-") || isLiveBroadcast;
  const liveGap = isLiveBroadcast && buffered > 0 ? Math.max(0, buffered - currentTime) : 0;
  const liveAtEdge = !isLiveBroadcast || liveGap <= 12;
  const eyebrow = isLiveSports
    ? "LIVE"
    : `${title.kind === "movie" ? "MOVIE" : "SERIES"}${title.year > 0 ? ` · ${title.year}` : ""}`;
  const bannerError = allFailed ? null : streamError;
  const showBandwidthChip = profile.lowBandwidth || networkMode === "saver";
  const isResolving = plan === null && sources.length === 0;
  const isUnavailable = plan !== null && sources.length === 0;
  const noPlayableSources = allFailed !== null;
  const activeProviders = PLAYBACK_PROVIDERS.filter((provider) => {
    if (isAnimeTitle) return Boolean(provider.anime);
    if (provider.anime) return false;
    // Debrid is optional: only show it once the backend reports it configured
    // and queried for this title.
    if (provider.id === "debrid") return providerProgress.debrid !== undefined;
    return true;
  });
  const foundSourcesCount = Object.values(providerProgress).reduce(
    (sum, item) => sum + (item.status === "ok" ? (item.sources ?? 0) : 0),
    0,
  );

  const subtitleOptions = [
    ...embeddedSubs.map((sub, index) => ({
      id: `embedded:${sub.id}`,
      // Backend labels are normalized (for example "English",
      // "English (Signs & Songs)", "OpenSubtitles · English"); do not append
      // the raw language code again.
      label: sub.label || sub.language || `Subtitle ${index + 1}`,
      kind: "embedded" as const,
    })),
    ...(customSub ? [{ id: "custom", label: `Local file · ${customSub.label}`, kind: "custom" as const }] : []),
  ];

  return (
    <div
      ref={containerRef}
      data-lenis-prevent
      className={`${styles.player} ${ambientLight ? styles.ambientPlayer : ""} ${!controlsVisible && playing ? styles.hideCursor : ""}`}
      onMouseMove={wakeControls}
      onDragOver={(e) => { e.preventDefault(); setDragActive(true); }}
      onDragLeave={() => setDragActive(false)}
      onDrop={handleDrop}
    >
      {/* Only the video layer adjusts brightness so subtitles and UI stay crisp. */}
      <video
        ref={videoRef}
        className={`${styles.video} ${ambientLight ? styles.ambientVideo : ""} ${sdrToneMap ? styles.toneMapSDR : ""}`}
        style={{
          filter: pictureFilter(picturePreset, brightness),
          objectFit: zoomToFill ? "cover" : "contain",
          transform: zoomFillTransform
            ? `translate(${zoomFillTransform.translateX.toFixed(2)}px, ${zoomFillTransform.translateY.toFixed(2)}px) scale(${zoomFillTransform.scale.toFixed(4)})`
            : undefined,
          transformOrigin: "center center",
        }}
        playsInline
        crossOrigin="anonymous"
        preload="auto"
        poster={title.images?.heroOriginal || title.images?.hero || title.artwork || title.poster || undefined}
        onClick={() => { setSettingsOpen(false); setShortcutsOpen(false); togglePlay(); }}
        onDoubleClick={() => void toggleFullscreen()}
        onPlay={() => { setNextPrompt(false); setPlaying(true); setMuted(videoRef.current?.muted ?? false); wakeControls(); }}
        onPause={() => { setPlaying(false); setBuffering(false); setControlsVisible(true); }}
        onVolumeChange={(e) => {
          setMuted(e.currentTarget.muted);
          setVolume(e.currentTarget.volume);
        }}
        onEnded={() => {
          setPlaying(false);
          if (sleepChoice === -1) { setSleepChoice(0); return; }
          if (loop && !isLiveBroadcast) {
            if (isRemux) void restartRemux(0, true);
            else if (videoRef.current) { videoRef.current.currentTime = 0; void videoRef.current.play().catch(() => {}); }
          } else if (autoNext && nextEpisode && onPlayNext && !isLiveBroadcast) setNextPrompt(true);
        }}
        onWaiting={() => {
          setBuffering(true);
          if (
            sourceAttempt.current.started &&
            !sourceAttempt.current.waitingSince &&
            !videoRef.current?.seeking &&
            !document.hidden
          ) {
            sourceAttempt.current.waitingSince = performance.now();
          }
        }}
        onPlaying={() => {
          setBuffering(false);
          const attempt = sourceAttempt.current;
          if (!activeSource || attempt.id !== activeSource.id) return;
          if (!attempt.started) {
            attempt.started = true;
            // Pin the source once it actually reached playback so later plan
            // refreshes or re-ranking cannot change what is on screen.
            setActiveSourceId(activeSource.id);
            recordSourceOutcome(activeSource, "start", { milliseconds: performance.now() - attempt.start });
            if (!rememberedSourceIdsRef.current.has(activeSource.id)) {
              rememberedSourceIdsRef.current.add(activeSource.id);
              rememberPlayedSource(activeSource, memoryContext);
            }
          } else if (attempt.waitingSince && performance.now() - attempt.waitingSince > 2000 && !document.hidden) {
            recordSourceOutcome(activeSource, "stall", { milliseconds: performance.now() - attempt.waitingSince });
          }
          attempt.waitingSince = 0;
        }}
        onCanPlay={() => setBuffering(false)}
        onProgress={(e) => {
          const v = e.currentTarget;
          if (v.buffered.length > 0) setBuffered(v.buffered.end(v.buffered.length - 1));
        }}
        onSeeked={() => {
          sourceAttempt.current.waitingSince = 0;
          pendingSeekRef.current = null;
        }}
        onTimeUpdate={(e) => {
          const v = e.currentTarget;
          if (remuxSeekTarget !== null) return;
          const logicalTime = v.currentTime + timelineOffset;
          if (pendingSeekRef.current !== null && Math.abs(logicalTime - pendingSeekRef.current) > 1.5) {
            return;
          }
          if (pendingSeekRef.current !== null) {
            pendingSeekRef.current = null;
          }
          setCurrentTime(isRemux && expectedDuration > 0 ? Math.min(logicalTime, expectedDuration) : logicalTime);
          if (v.buffered.length > 0) {
            setBuffered(timelineOffset + v.buffered.end(v.buffered.length - 1));
          }
        }}
        onDurationChange={(e) => {
          const localDuration = e.currentTarget.duration;
          if (isRemux && expectedDuration > 0) setDuration(expectedDuration);
          else if (Number.isFinite(localDuration) && localDuration > 0) setDuration(timelineOffset + localDuration);
        }}
        onLoadedMetadata={(e) => {
          const v = e.currentTarget;
          if (!activeSource?.skipRuntimeCheck) {
            const mismatch = runtimeMismatchReason(v.duration, expectedRuntimeMinutes, isSeries);
            if (mismatch) {
              handleSourceFailed(mismatch);
              return;
            }
          }
          if (isRemux) {
            setDuration(expectedDuration || (Number.isFinite(v.duration) ? timelineOffset + v.duration : timelineOffset));
            setCurrentTime(timelineOffset);
          } else if (Number.isFinite(v.duration)) {
            setDuration(v.duration);
          }
          if (!isRemux && startPosition > 2 && Number.isFinite(v.duration)) {
            setCurrentTime(Math.min(startPosition, Math.max(0, v.duration - 1)));
          }
          setMediaReady(true);
        }}
      >
        {embeddedSubs.map((sub, index) => (
          <track
            key={`${activeSource?.id ?? "source"}-${sub.id || "sub"}-${index}-${timelineOffset}`}
            onLoad={(event) => {
              if (timelineOffset === 0) return;
              const track = event.currentTarget.track;
              for (const cue of Array.from(track.cues ?? [])) {
                if (cue.endTime <= timelineOffset) track.removeCue(cue);
                else {
                  cue.startTime = Math.max(0, cue.startTime - timelineOffset);
                  cue.endTime -= timelineOffset;
                }
              }
            }}
            kind="subtitles"
            label={sub.label || `Subtitle ${index + 1}`}
            srcLang={sub.language || "und"}
            src={sub.url}
          />
        ))}
        {customSub && (
          <track
            key={`${customSub.url}-${timelineOffset}`}
            onLoad={(event) => {
              if (timelineOffset === 0) return;
              const track = event.currentTarget.track;
              for (const cue of Array.from(track.cues ?? [])) {
                if (cue.endTime <= timelineOffset) track.removeCue(cue);
                else {
                  cue.startTime = Math.max(0, cue.startTime - timelineOffset);
                  cue.endTime -= timelineOffset;
                }
              }
            }}
            kind="subtitles"
            label={customSub.label}
            srcLang={customSub.language}
            src={customSub.url}
          />
        )}
      </video>

      <SubtitleOverlay
        lines={effectiveSubtitleId === "off" ? [] : activeCueLines}
        style={subtitleStyle}
        controlsVisible={controlsVisible || !playing}
      />

      <input ref={fileInputRef} type="file" accept=".vtt,.srt" hidden onChange={handleFileInput} />

      {dragActive && <div className={styles.dropOverlay}>Drop .vtt or .srt subtitle file</div>}
      {(buffering || remuxSeekTarget !== null) && (
        <div className={styles.bufferLoader}>
          <SegmentLoader size="md" variant="pulse" label={remuxSeekTarget !== null ? `Seeking to ${formatTime(remuxSeekTarget)}` : "Buffering"} />
          {remuxSeekTarget !== null && <span className={styles.seekStatus}>Seeking to {formatTime(remuxSeekTarget)}…</span>}
        </div>
      )}
      {bannerError && <div className={styles.errorBanner}>{bannerError}</div>}
      {toast && <div className={styles.toast} role="status">{toast}</div>}

      {isResolving && (
        <div className={styles.resolvingOverlay}>
          <div className={styles.resolvingCenter} role="status" aria-live="polite">
            <p className={styles.resolvingTitle}>{title.title}</p>
            <p className={styles.resolvingMeta}>
              {[
                title.year > 0 ? String(title.year) : "",
                isSeries ? `S${String(season).padStart(2, "0")}E${String(episode).padStart(2, "0")}` : "",
                savedResume > 5 ? `Resuming ${formatTime(savedResume)}` : "",
                foundSourcesCount > 0 ? `${foundSourcesCount} ready` : "Finding streams",
                `${resolveElapsed}s`,
              ].filter(Boolean).join(" · ")}
            </p>

            <div className={styles.resolvingLoader}>
              <SegmentLoader size="md" variant="dual" label="Finding streams" />
            </div>

            {activeProviders.length > 0 && (
              <div
                className={`${styles.sourceGrid} ${activeProviders.length <= 2 ? styles.sourceGridCompact : ""}`}
                aria-label="Stream providers"
              >
                {activeProviders.map((provider) => {
                  const state = providerProgress[provider.id];
                  const status = state?.status ?? "queued";
                  const count = status === "ok" ? (state?.sources ?? 0) : 0;
                  return (
                    <div
                      key={provider.id}
                      className={`${styles.sourceCell} ${styles[`source_${status}`]}`}
                      title={state?.error ?? status}
                    >
                      <span className={styles.sourceCellName}>
                        {provider.label}
                        {count > 0 && <em>{count}</em>}
                      </span>
                      <span className={styles.sourceCellBar} aria-hidden />
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </div>
      )}

      {(isUnavailable || noPlayableSources) && (
        <div className={styles.resolvingOverlay}>
          <div className={styles.resolvingCenter} role="alert">
            <p className={styles.resolvingTitle}>
              {noPlayableSources ? "No playable sources" : "No sources found"}
            </p>
            <p className={styles.resolvingHint}>
              {noPlayableSources
                ? `Available streams did not match ${title.title} or could not be played.`
                : `Nothing is available for ${title.title} right now.`}
            </p>
            <p className={styles.resolvingFoot}>Try again later or choose another title</p>
          </div>
        </div>
      )}

      {/* Top chrome */}
      <div className={`${styles.chrome} ${styles.topBar} ${controlsVisible || !playing ? styles.visible : ""}`}>
        <div className={styles.titleBlock}>
          {onBack ? (
            <button type="button" onClick={onBack} className={styles.roundIcon} aria-label="Back">
              <ArrowLeft size={17} strokeWidth={1.8} aria-hidden />
            </button>
          ) : (
            <Link href={backHref ?? `/title/${title.id}`} className={styles.roundIcon} aria-label="Back">
              <ArrowLeft size={17} strokeWidth={1.8} aria-hidden />
            </Link>
          )}
          <div className={styles.titleMeta}>
            <span className={styles.eyebrow}>{eyebrow}</span>
            <h1>{title.title}</h1>
          </div>
        </div>

        <div className={styles.topActions}>
          {plan?.mode === "preview" && <span className={styles.statusChip}>HLS preview</span>}
          {isResolving ? (
            <span className={`${styles.statusChip} ${styles.resolvingChip}`}>
              <span className={styles.chipDot} aria-hidden /> Finding sources…
            </span>
          ) : (isUnavailable || noPlayableSources) ? (
            <span className={styles.statusChip}>{noPlayableSources ? "No playable sources" : "No sources"}</span>
          ) : activeSource && (
            <button
              type="button"
              className={`${styles.statusChip} ${styles.sourceChip}`}
              title={videoFrame.width > 0 ? `${activeSource.label} · ${videoFrame.width}×${videoFrame.height} · ${aspectRatioLabel(videoFrame.width, videoFrame.height)}` : activeSource.label}
              onClick={() => {
                if (sources.length <= 1) return;
                setSettingsOpen(true);
                setSettingsPage("source");
                setShortcutsOpen(false);
              }}
            >
              {sourceIndex + 1}/{sources.length} · {activeSource.label}
              {" · "}
              {currentHeight ? `${currentHeight}p` : activeSource.quality || activeSource.type.toUpperCase()}
              {currentBitrateKbps ? ` · ${(currentBitrateKbps / 1000).toFixed(1)} Mbps` : ""}
            </button>
          )}
          {showBandwidthChip && (
            <span className={styles.statusChip}>{profile.label} · ≤{profile.maxHeight}p</span>
          )}
          {sleepChoice !== 0 && (
            <span className={styles.statusChip}>
              Sleep · {sleepChoice === -1 ? "End" : `${sleepChoice}m`}
            </span>
          )}
          <div className={styles.popoverWrap}>
            <button
              type="button"
              className={`${styles.roundIcon} ${shortcutsOpen ? styles.roundActive : ""}`}
              aria-label="Keyboard shortcuts"
              title="Keyboard shortcuts"
              onClick={() => { setShortcutsOpen((v) => !v); setSettingsOpen(false); }}
            >
              <Keyboard size={17} strokeWidth={1.7} aria-hidden />
            </button>
            {shortcutsOpen && (
              <div className={styles.shortcutsCard}>
                <div className={styles.panelHead}>
                  <span>Shortcuts</span>
                  <button type="button" onClick={() => setShortcutsOpen(false)} aria-label="Close">
                    <X size={15} aria-hidden />
                  </button>
                </div>
                {shortcuts.map((item) => (
                  <div key={item.key} className={styles.shortcutRow}>
                    <kbd>{item.key}</kbd>
                    <span>{item.action}</span>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Skip segment floating pill */}
      {activeSkip && (
        <button
          type="button"
          className={styles.skipBtn}
          onClick={() => {
            commitSeek(activeSkip.endMs / 1000);
          }}
        >
          <FastForward size={15} aria-hidden />
          <span>Skip {activeSkip.type}</span>
        </button>
      )}

      {/* Center play trigger while paused */}
      {sources.length > 0 && !allFailed && !playing && !buffering && remuxSeekTarget === null && (
        <button type="button" className={styles.centerPlay} onClick={togglePlay} aria-label="Play">
          <Play size={30} fill="currentColor" aria-hidden />
        </button>
      )}

      {/* Minimal editorial Playback Settings sheet */}
      {settingsOpen && (
        <div
          className={`${styles.settingsPanel} ${styles.settingsPanelSheet} ${settingsPage === "torrent" || (settingsPage === "captions" && subtitleTab === "style") ? styles.settingsPanelWide : ""}`}
          data-lenis-prevent
          role="dialog"
          aria-label="Playback settings"
        >
          {settingsPage === "root" ? (
            <>
              <div className={styles.panelHead}>
                <span>Playback</span>
                <button type="button" onClick={() => setSettingsOpen(false)} aria-label="Close settings">
                  <X size={15} aria-hidden />
                </button>
              </div>

              <div className={styles.sheetList}>
                <button type="button" className={styles.sheetRow} onClick={() => setSettingsPage("quality")}>
                  <span className={styles.sheetLabel}><SlidersHorizontal size={14} className={styles.sheetIcon} aria-hidden />Quality</span>
                  <span className={styles.sheetValue}>
                    {activeQuality === -1 && currentHeight ? `${currentHeight}p` : activeQualityLabel}
                    <ChevronRight size={13} aria-hidden />
                  </span>
                </button>

                {sources.length > 1 && (
                  <button type="button" className={styles.sheetRow} onClick={() => setSettingsPage("source")}>
                    <span className={styles.sheetLabel}><Layers size={14} className={styles.sheetIcon} aria-hidden />Source</span>
                    <span className={styles.sheetValue}>
                      {sourceIndex + 1} / {sources.length}
                      <ChevronRight size={13} aria-hidden />
                    </span>
                  </button>
                )}

                <button
                  type="button"
                  className={styles.sheetRow}
                  onClick={() => { setSubtitleTab("tracks"); setSettingsPage("captions"); }}
                >
                  <span className={styles.sheetLabel}>
                    <Captions size={14} className={styles.sheetIcon} aria-hidden />
                    Subtitles
                    {captionsOn && <span className={styles.sheetDot} aria-hidden />}
                  </span>
                  <span className={`${styles.sheetValue} ${captionsOn ? styles.sheetValueActive : ""}`}>
                    {captionsOn ? selectedSubtitleLabel.split("·").pop()?.trim() || selectedSubtitleLabel : "Off"}
                    <ChevronRight size={13} aria-hidden />
                  </span>
                </button>

                <button type="button" className={styles.sheetRow} onClick={() => setSettingsPage("audio")}>
                  <span className={styles.sheetLabel}>
                    <AudioLines size={14} className={styles.sheetIcon} aria-hidden />
                    Audio
                    {audioDelayMs > 0 && <span className={styles.sheetDot} aria-hidden />}
                  </span>
                  <span className={`${styles.sheetValue} ${audioDelayMs > 0 ? styles.sheetValueActive : ""}`}>
                    {audioDelayMs > 0
                      ? `+${audioDelayMs}ms`
                      : audioTracks.length > 1
                        ? (audioTracks.find((t) => t.id === activeAudio)?.name ?? "Default")
                        : "Sync"}
                    <ChevronRight size={13} aria-hidden />
                  </span>
                </button>

                <button type="button" className={styles.sheetRow} onClick={() => setSettingsPage("speed")}>
                  <span className={styles.sheetLabel}><Gauge size={14} className={styles.sheetIcon} aria-hidden />Speed</span>
                  <span className={styles.sheetValue}>
                    {playbackRate === 1 ? "Normal" : `${playbackRate}×`}
                    <ChevronRight size={13} aria-hidden />
                  </span>
                </button>

                {!isAnimeTitle && (
                  <button type="button" className={styles.sheetRow} onClick={() => setSettingsPage("torrent")}>
                    <span className={styles.sheetLabel}><HardDriveDownload size={14} className={styles.sheetIcon} aria-hidden />Torrent</span>
                    <span className={styles.sheetValue}>
                      {torrentd
                        ? torrentSearchState === "loading"
                          ? "Searching…"
                          : torrentReleases.length > 0
                            ? `${torrentReleases.length} ready`
                            : "Ready"
                        : torrentdChecked
                          ? "Offline"
                          : "Checking…"}
                      <ChevronRight size={13} aria-hidden />
                    </span>
                  </button>
                )}

                <button type="button" className={styles.sheetRow} onClick={() => setSettingsPage("network")}>
                  <span className={styles.sheetLabel}><Wifi size={14} className={styles.sheetIcon} aria-hidden />Bandwidth</span>
                  <span className={styles.sheetValue}>
                    {profile.label === "High quality" ? `High · ${profile.maxHeight}p` : profile.label === "Data saver" ? `Saver · ${profile.maxHeight}p` : `${profile.label} · ${profile.maxHeight}p`}
                    <ChevronRight size={13} aria-hidden />
                  </span>
                </button>

                <button type="button" className={styles.sheetRow} onClick={() => setSettingsPage("picture")}>
                  <span className={styles.sheetLabel}><Sparkles size={14} className={styles.sheetIcon} aria-hidden />Picture</span>
                  <span className={styles.sheetValue}>
                    {picturePresets.find((p) => p.id === picturePreset)?.label ?? "Original"}
                    <ChevronRight size={13} aria-hidden />
                  </span>
                </button>

                <button type="button" className={styles.sheetRow} onClick={() => setSettingsPage("sleep")}>
                  <span className={styles.sheetLabel}><Moon size={14} className={styles.sheetIcon} aria-hidden />Sleep timer</span>
                  <span className={styles.sheetValue}>
                    {sleepOptions.find((o) => o.minutes === sleepChoice)?.label ?? `${sleepChoice}m`}
                    <ChevronRight size={13} aria-hidden />
                  </span>
                </button>
              </div>

              <div className={styles.sheetDivider} />

              <div className={styles.sheetList}>
                {!isLiveBroadcast && (
                  <button
                    type="button"
                    className={styles.sheetRow}
                    aria-pressed={loop}
                    onClick={() => { setLoop((value) => !value); if (sleepChoice === -1) applySleepTimer(0); }}
                  >
                    <span className={styles.sheetLabel}><Repeat size={14} className={styles.sheetIcon} aria-hidden />Loop playback</span>
                    <span className={`${styles.switchTrack} ${loop ? styles.switchOn : ""}`} aria-hidden>
                      <span className={styles.switchThumb} />
                    </span>
                  </button>
                )}
                <button
                  type="button"
                  className={styles.sheetRow}
                  aria-pressed={boosted}
                  onClick={() => void toggleBoost().catch((err: Error) => showToast(err.message))}
                >
                  <span className={styles.sheetLabel}><Volume2 size={14} className={styles.sheetIcon} aria-hidden />Volume boost</span>
                  <span className={`${styles.switchTrack} ${boosted ? styles.switchOn : ""}`} aria-hidden>
                    <span className={styles.switchThumb} />
                  </span>
                </button>
              </div>

              <div className={styles.sheetDivider} />

              <div className={styles.menuList}>
                {nextEpisode && <button type="button" className={styles.menuRow} aria-pressed={autoNext} onClick={() => { toggleAutoNext(); setNextPrompt(false); }}><span className={styles.sheetLabel}><SkipForward size={14} className={styles.sheetIcon} aria-hidden />Auto next episode</span><span className={styles.menuValue}>{autoNext ? "On" : "Off"}</span></button>}
                {!isLiveBroadcast && <button type="button" className={styles.menuRow} aria-pressed={seekPreviews} onClick={toggleSeekPreviews}><span className={styles.sheetLabel}><Eye size={14} className={styles.sheetIcon} aria-hidden />Seek previews</span><span className={styles.menuValue}>{seekPreviews ? "On" : "Off"}</span></button>}
                <button type="button" className={styles.menuRow} disabled={!toneMapSupported} aria-pressed={sdrToneMap} onClick={toggleSdrToneMap}><span className={styles.sheetLabel}><Contrast size={14} className={styles.sheetIcon} aria-hidden />HDR output</span><span className={styles.menuValue}>{toneMapSupported ? (sdrToneMap ? "SDR limit" : "Auto") : "Browser managed"}</span></button>
              </div>
              <div className={styles.toolActions}>
                <button type="button" onClick={() => void captureFrame()}><Camera size={13} /><span>Capture</span></button>
                <button type="button" onClick={() => setSettingsPage("stats")}><Activity size={13} /><span>Stats</span></button>
                <button type="button" onClick={() => { setSettingsOpen(false); setShortcutsOpen(true); }}><Keyboard size={13} /><span>Keys</span></button>
              </div>
            </>
          ) : (
            <>
              <div className={styles.panelHead}>
                <button type="button" className={styles.subBack} onClick={() => setSettingsPage("root")}>
                  <ChevronLeft size={16} aria-hidden />
                  <span>
                    {settingsPage === "picture" ? "Picture" : settingsPage === "stats" ? "Playback stats" : settingsPage === "quality" ? "Quality"
                      : settingsPage === "speed" ? "Speed"
                        : settingsPage === "sleep" ? "Sleep timer"
                          : settingsPage === "audio" ? "Audio"
                            : settingsPage === "source" ? "Source"
                              : settingsPage === "network" ? "Bandwidth"
                                : settingsPage === "torrent" ? "Torrent"
                                  : "Subtitles"}
                  </span>
                </button>
                <button type="button" onClick={() => { setSettingsOpen(false); setSettingsPage("root"); }} aria-label="Close settings">
                  <X size={15} aria-hidden />
                </button>
              </div>

              <div className={styles.menuList}>
                {settingsPage === "picture" && <>
                  {picturePresets.map((preset) => <button key={preset.id} type="button" className={styles.optionRow} onClick={() => setPicturePreset(preset.id)}><span>{preset.label}</span>{picturePreset === preset.id && <Check size={15} />}</button>)}
                  <div className={styles.sliderRow}><div className={styles.sliderHead}><span>Exposure</span><em>{brightness}%</em></div><input type="range" min={60} max={160} step={5} value={brightness} style={{ ["--pct" as string]: `${((brightness - 60) / 100) * 100}%` }} aria-label="Exposure" onChange={(e) => setBrightness(Number(e.target.value))} /></div>
                  <button type="button" className={styles.menuRow} aria-pressed={ambientLight} onClick={() => setAmbientLight((value) => !value)}><span>Ambient glow</span><span className={styles.menuValue}>{ambientLight ? "On" : "Off"}</span></button>
                  <button type="button" className={styles.menuRow} aria-pressed={zoomToFill} onClick={() => setZoomToFill((value) => !value)}><span>Zoom to fill</span><span className={styles.menuValue}>{zoomToFill ? "On" : "Off"}</span></button>
                  <div className={styles.pictureHint}>
                    <span>
                      {videoFrame.width > 0
                        ? `${videoFrame.width} × ${videoFrame.height} · ${aspectRatioLabel(videoFrame.width, videoFrame.height)}`
                        : "Picture details appear when playback starts"}
                    </span>
                    <span>{formatBarsSummary(bakedBars)}</span>
                    {hasBakedBars(bakedBars) && (
                      <span>{zoomToFill ? "Zoom to fill crops the baked-in bars" : "Zoom to fill removes the baked-in bars"}</span>
                    )}
                  </div>
                </>}
                {settingsPage === "stats" && (
                  <PlayerStats
                    videoRef={videoRef}
                    bitrate={currentBitrateKbps}
                    source={activeSource?.label}
                    zoomToFill={zoomToFill}
                    bakedBars={bakedBars}
                  />
                )}
                {settingsPage === "quality" && qualities.map((q) => (
                  <button
                    key={q.index}
                    type="button"
                    className={styles.optionRow}
                    onClick={() => { setQuality(q.index); setSettingsPage("root"); }}
                  >
                    <span>{q.label}</span>
                    {q.index === activeQuality && <Check size={15} aria-hidden />}
                  </button>
                ))}

                {settingsPage === "speed" && speeds.map((rate) => (
                  <button
                    key={rate}
                    type="button"
                    className={styles.optionRow}
                    onClick={() => { changeSpeed(rate); setSettingsPage("root"); }}
                  >
                    <span>{rate === 1 ? "Normal" : `${rate}×`}</span>
                    {rate === playbackRate && <Check size={15} aria-hidden />}
                  </button>
                ))}

                {settingsPage === "speed" && <form className={styles.customOption} onSubmit={(e) => { e.preventDefault(); if (customSpeed >= 0.25 && customSpeed <= 3) { changeSpeed(customSpeed); setSettingsPage("root"); } }}><label>Custom <input aria-label="Custom speed" type="number" min={0.25} max={3} step={0.05} value={customSpeed} onChange={(e) => setCustomSpeed(Number(e.target.value))} /></label><button type="submit">Apply</button></form>}

                {settingsPage === "sleep" && sleepOptions.filter((option) => !isLiveBroadcast || option.minutes !== -1).map((opt) => (
                  <button
                    key={opt.label}
                    type="button"
                    className={styles.optionRow}
                    onClick={() => { applySleepTimer(opt.minutes); setSettingsPage("root"); }}
                  >
                    <span>{opt.label === "End" ? "End of title" : opt.label}</span>
                    {sleepChoice === opt.minutes && <Check size={15} aria-hidden />}
                  </button>
                ))}

                {settingsPage === "sleep" && <form className={styles.customOption} onSubmit={(e) => { e.preventDefault(); if (customSleep >= 1 && customSleep <= 720) { applySleepTimer(customSleep); setSettingsPage("root"); } }}><label>Minutes <input aria-label="Custom sleep minutes" type="number" min={1} max={720} value={customSleep} onChange={(e) => setCustomSleep(Number(e.target.value))} /></label><button type="submit">Set</button></form>}

                {settingsPage === "audio" && (
                  <>
                    {audioTracks.length > 1 && audioTracks.map((track) => (
                      <button
                        key={track.id}
                        type="button"
                        className={styles.optionRow}
                        onClick={() => { setAudioTrack(track.id); setSettingsPage("root"); }}
                      >
                        <span>{track.name}</span>
                        {track.id === activeAudio && <Check size={15} aria-hidden />}
                      </button>
                    ))}
                    <div className={styles.sliderRow}>
                      <div className={styles.sliderHead}>
                        <span>Audio delay</span>
                        <em>{audioDelayMs === 0 ? "0 ms" : `+${audioDelayMs} ms`}</em>
                      </div>
                      <input
                        type="range"
                        min={0}
                        max={1500}
                        step={25}
                        value={audioDelayMs}
                        style={{ ["--pct" as string]: `${(audioDelayMs / 1500) * 100}%` }}
                        aria-label="Audio delay in milliseconds"
                        onChange={(e) => void setAudioDelayMs(Number(e.target.value)).catch((err: Error) => showToast(err.message))}
                      />
                      <div className={styles.syncMiniRow}>
                        <button
                          type="button"
                          disabled={audioDelayMs <= 0}
                          onClick={() => void setAudioDelayMs(Math.max(0, audioDelayMs - 25)).catch((err: Error) => showToast(err.message))}
                        >
                          −25
                        </button>
                        <button
                          type="button"
                          disabled={audioDelayMs === 0}
                          onClick={() => void setAudioDelayMs(0).catch((err: Error) => showToast(err.message))}
                        >
                          Reset
                        </button>
                        <button
                          type="button"
                          disabled={audioDelayMs >= 1500}
                          onClick={() => void setAudioDelayMs(Math.min(1500, audioDelayMs + 25)).catch((err: Error) => showToast(err.message))}
                        >
                          +25
                        </button>
                      </div>
                      <p className={styles.syncHint}>
                        Pushes audio later (0 to +1500 ms) when sound arrives before picture. Browsers cannot pull audio earlier than 0 ms.
                      </p>
                    </div>
                  </>
                )}

                {settingsPage === "source" && sources.map((src, idx) => (
                  <button
                    key={src.id}
                    type="button"
                    className={styles.optionRow}
                    onClick={() => { selectSource(idx); setSettingsPage("root"); }}
                  >
                    <span>
                      {src.label}{src.quality ? ` · ${src.quality}` : ""}<small className={styles.sourceHealth}>{sourceHealthLabel(src)}</small>
                      {preferredSource && preferenceRank(src, preferredSource) >= 2 ? <span className={styles.optionMeta}> · Last used</span> : null}
                      {src.subtitles && src.subtitles.length > 0 ? <span className={styles.optionMeta}> · CC {src.subtitles.length}</span> : null}
                    </span>
                    {idx === sourceIndex && <Check size={15} aria-hidden />}
                  </button>
                ))}

                {settingsPage === "network" && NETWORK_MODE_OPTIONS.map((option) => (
                  <button
                    key={option.value}
                    type="button"
                    className={styles.optionRow}
                    onClick={() => { setNetworkMode(option.value); setSettingsPage("root"); }}
                  >
                    <span>{option.label} <span className={styles.optionMeta}>· {option.hint}</span></span>
                    {option.value === networkMode && <Check size={15} aria-hidden />}
                  </button>
                ))}

                {settingsPage === "captions" && (
                  <>
                    <div className={styles.torrentFilters} role="tablist" aria-label="Subtitle settings">
                      <button
                        type="button"
                        role="tab"
                        aria-selected={subtitleTab === "tracks"}
                        className={`${styles.torrentFilter} ${subtitleTab === "tracks" ? styles.torrentFilterActive : ""}`}
                        onClick={() => setSubtitleTab("tracks")}
                      >
                        Tracks
                      </button>
                      <button
                        type="button"
                        role="tab"
                        aria-selected={subtitleTab === "style"}
                        className={`${styles.torrentFilter} ${subtitleTab === "style" ? styles.torrentFilterActive : ""}`}
                        onClick={() => setSubtitleTab("style")}
                      >
                        Style
                      </button>
                    </div>

                    {subtitleTab === "tracks" ? (
                      <>
                        <button
                          type="button"
                          className={styles.optionRow}
                          onClick={() => { chooseSubtitle("off"); setSettingsPage("root"); }}
                        >
                          <span>Off</span>
                          {effectiveSubtitleId === "off" && <Check size={15} aria-hidden />}
                        </button>
                        {subtitleOptions.map((option, optionIndex) => (
                          <button
                            key={`${option.id}-${optionIndex}`}
                            type="button"
                            className={styles.optionRow}
                            onClick={() => { chooseSubtitle(option.id); setSettingsPage("root"); }}
                          >
                            <span className={styles.optionTruncate}>{option.label}</span>
                            {effectiveSubtitleId === option.id && <Check size={15} aria-hidden />}
                          </button>
                        ))}
                        <button
                          type="button"
                          className={styles.optionRow}
                          onClick={() => {
                            setSettingsOpen(false);
                            setSettingsPage("root");
                            fileInputRef.current?.click();
                          }}
                        >
                          <span>Load .vtt or .srt file…</span>
                        </button>
                      </>
                    ) : (
                      <SubtitleCustomizer
                        style={subtitleStyle}
                        onChange={updateSubtitleStyle}
                        onReset={resetSubtitleStyle}
                      />
                    )}
                  </>
                )}

                {settingsPage === "torrent" && (
                  <div className={styles.torrentPanel}>
                    {torrentBusy && (
                      <div className={styles.torrentLoading}>
                        <SegmentLoader size="sm" variant="charge" label="Preparing torrent" />
                        <span>{torrentBusyLabel}…</span>
                      </div>
                    )}
                    {torrentError && <p className={styles.torrentError}>{torrentError}</p>}
                    {!torrentd && torrentdChecked && (
                      <div className={styles.torrentEmpty}>
                        <strong>Local torrent daemon offline</strong>
                        <p>Start it in your backend folder to stream magnet releases directly.</p>
                        <code className={styles.torrentCmd}>cd backend &amp;&amp; go run ./cmd/torrentd</code>
                        <button
                          type="button"
                          className={styles.torrentAction}
                          onClick={() => setTorrentRefreshKey((key) => key + 1)}
                        >
                          <RefreshCw size={13} aria-hidden />
                          <span>Check again</span>
                        </button>
                      </div>
                    )}
                    {torrentd && (
                      <>
                        <div className={styles.torrentStatus}>
                          <span className={styles.torrentStatusText}>torrentd {torrentd.version}</span>
                        </div>
                        {torrentSession && (
                          <div className={styles.torrentSession}>
                            <div className={styles.torrentSessionRow}>
                              <strong>{torrentRemux ? "Remuxing" : "Streaming"}</strong>
                              <span>
                                {formatDataSize(torrentSession.status.bytesCompleted)}
                                {" · "}{(torrentSession.status.downloadRate / 1e6).toFixed(1)} MB/s
                                {" · "}{torrentSession.status.peers} peers
                                {" · "}{Math.round((torrentSession.status.progress ?? 0) * 100)}%
                              </span>
                            </div>
                            <div className={styles.torrentProgress} aria-hidden>
                              <span
                                style={{
                                  width: `${Math.min(100, Math.max(0, Math.round((torrentSession.status.progress ?? 0) * 100)))}%`,
                                }}
                              />
                            </div>
                          </div>
                        )}
                        {torrentSearchState === "loading" && (
                          <div className={styles.torrentLoading}>
                            <SegmentLoader size="sm" variant="whip" label="Searching releases" />
                            <span>Searching Torrentio, StremThru, Comet, TPB, EZTV, YTS and Knaben…</span>
                          </div>
                        )}
                        {torrentSearchState === "error" && (
                          <p className={styles.torrentError}>{torrentSearchError || "Torrent search failed"}</p>
                        )}
                        {torrentSearchState === "ready" && torrentReleases.length === 0 && (
                          <p className={styles.torrentHint}>No torrent releases found for this title.</p>
                        )}
                        {torrentSearchState === "ready" && torrentReleases.length > 0 && (
                          <>
                            <div className={styles.torrentFilters} role="tablist" aria-label="Torrent indexer">
                              {(["all", "Torrentio", "StremThru", "Comet", "TPB", "EZTV", "YTS", "Knaben"] as const).map((provider) => {
                                const count = provider === "all"
                                  ? torrentReleases.length
                                  : torrentReleases.filter((r) => r.indexer === provider).length;
                                if (provider !== "all" && count === 0) return null;
                                return (
                                  <button
                                    key={provider}
                                    type="button"
                                    role="tab"
                                    aria-selected={torrentProvider === provider}
                                    className={`${styles.torrentFilter} ${torrentProvider === provider ? styles.torrentFilterActive : ""}`}
                                    onClick={() => setTorrentProvider(provider)}
                                  >
                                    {provider === "all" ? "All" : provider}
                                    <span className={styles.torrentFilterCount}>{count}</span>
                                  </button>
                                );
                              })}
                            </div>
                            <div className={styles.torrentList} data-lenis-prevent>
                              {torrentReleases
                                .filter((release) => torrentProvider === "all" || release.indexer === torrentProvider)
                                .map((release) => (
                                  <button
                                    key={`${release.infoHash}-${release.fileIdx}`}
                                    type="button"
                                    className={styles.torrentRelease}
                                    disabled={torrentBusy}
                                    onClick={() => void playTorrentRelease(release)}
                                  >
                                    <span className={styles.torrentReleaseTitle}>{torrentReleaseTitle(release)}</span>
                                    <span className={styles.torrentReleaseMeta}>
                                      <span>{torrentReleaseSummary(release)}</span>
                                      <span className={styles.torrentReleaseIndexer}>{release.indexer}</span>
                                    </span>
                                  </button>
                                ))}
                            </div>
                          </>
                        )}
                        {(torrentBusy || torrentSession || torrentRemux || torrentSource) && (
                          <button
                            type="button"
                            className={styles.torrentAction}
                            onClick={stopTorrent}
                          >
                            <X size={13} aria-hidden />
                            <span>Stop torrent</span>
                          </button>
                        )}
                        <button
                          type="button"
                          className={styles.torrentAction}
                          disabled={torrentBusy}
                          onClick={() => setTorrentRefreshKey((key) => key + 1)}
                        >
                          <RefreshCw size={13} aria-hidden />
                          <span>Refresh sources</span>
                        </button>
                      </>
                    )}
                  </div>
                )}
              </div>
            </>
          )}
        </div>
      )}

      {nextPrompt && nextEpisode && onPlayNext && <NextEpisodePrompt next={nextEpisode} onPlay={advanceEpisode} onCancel={() => setNextPrompt(false)} />}
      {/* Bottom timeline + grouped frosted docks */}
      <div className={`${styles.chrome} ${styles.bottomBar} ${controlsVisible || !playing ? styles.visible : ""}`}>
        {isLiveBroadcast ? (
          <div className={`${styles.timelineRow} ${styles.liveRow}`}>
            <button
              type="button"
              className={`${styles.liveTrigger} ${liveAtEdge ? styles.liveTriggerEdge : ""}`}
              onClick={() => {
                if (!liveAtEdge) goToLive();
                wakeControls();
              }}
              aria-label={liveAtEdge ? "Live" : "Jump to live edge"}
            >
              <span className={styles.liveDot} aria-hidden />
              <span>{liveAtEdge ? "LIVE" : "Go live"}</span>
            </button>
            <div className={`${styles.liveRail} ${liveAtEdge ? styles.liveRailEdge : ""}`} aria-hidden>
              <span className={styles.liveFill} />
              <span className={styles.liveKnob} />
            </div>
          </div>
        ) : (
          <div className={styles.timelineRow}>
            <span className={styles.time}>{formatTime(displayTime)}</span>
            <div
              className={`${styles.timelineWrap} ${scrubTime !== null ? styles.timelineScrubbing : ""}`}
              onPointerDown={(e) => {
                if (e.button !== 0 && e.pointerType === "mouse") return;
                if (displayDuration <= 0) return;
                setNextPrompt(false);
                scrubbingRef.current = true;
                e.currentTarget.setPointerCapture(e.pointerId);
                const rect = e.currentTarget.getBoundingClientRect();
                const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
                const nextTime = ratio * displayDuration;
                setScrubTime(nextTime);
                setHoverTime({ x: ratio * rect.width, time: nextTime });
                wakeControls();
              }}
              onPointerMove={(e) => {
                const rect = e.currentTarget.getBoundingClientRect();
                const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
                const nextTime = ratio * displayDuration;
                setHoverTime({ x: ratio * rect.width, time: nextTime });
                if (scrubbingRef.current && displayDuration > 0) {
                  setScrubTime(nextTime);
                }
              }}
              onPointerUp={(e) => {
                if (!scrubbingRef.current) return;
                scrubbingRef.current = false;
                const rect = e.currentTarget.getBoundingClientRect();
                const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
                const target = ratio * displayDuration;
                setScrubTime(null);
                if (displayDuration > 0) {
                  commitSeek(target);
                }
              }}
              onPointerCancel={() => {
                scrubbingRef.current = false;
                setScrubTime(null);
              }}
              onPointerLeave={() => {
                if (!scrubbingRef.current) setHoverTime(null);
              }}
            >
              {hoverTime && displayDuration > 0 && (
                <span className={`${styles.hoverPill} ${seekThumbnail ? styles.hoverPreview : ""}`} style={{ left: seekThumbnail ? `clamp(86px, ${hoverTime.x}px, calc(100% - 86px))` : hoverTime.x }}>
                  {seekThumbnail && <img src={seekThumbnail} alt="" width={160} />}
                  {formatTime(hoverTime.time)}
                </span>
              )}
              <div className={styles.track}>
                <span className={styles.buffered} style={{ width: `${bufferPct}%` }} />
                {displayDuration > 0 && skipSegments.map((seg) => (
                  <span
                    key={`${seg.type}-${seg.startMs}`}
                    className={styles.marker}
                    style={{
                      left: `${(seg.startMs / 1000 / displayDuration) * 100}%`,
                      width: `${Math.max(0.6, ((seg.endMs - seg.startMs) / 1000 / displayDuration) * 100)}%`,
                    }}
                  />
                ))}
                <span className={styles.played} style={{ width: `${progress}%` }} />
                <span className={styles.thumb} style={{ left: `${progress}%` }} />
              </div>
            </div>
            <span className={styles.time}>{formatTime(displayDuration)}</span>
          </div>
        )}

        <div className={styles.dockRow}>
          <div className={styles.leftDock}>
            <button type="button" className={styles.playToggle} onClick={togglePlay} aria-label={playing ? "Pause" : "Play"}>
              {playing ? <Pause size={18} fill="currentColor" aria-hidden /> : <Play size={18} fill="currentColor" aria-hidden />}
            </button>

            <div className={styles.dock}>
              {!isLiveBroadcast && (
                <>
                  <button type="button" className={styles.dockBtn} onClick={() => seekBy(-10)} aria-label="Back 10 seconds">
                    <RotateCcw size={17} strokeWidth={1.8} aria-hidden />
                  </button>
                  <button type="button" className={styles.dockBtn} onClick={() => seekBy(10)} aria-label="Forward 10 seconds">
                    <RotateCw size={17} strokeWidth={1.8} aria-hidden />
                  </button>
                </>
              )}
              <div className={styles.volumeGroup}>
                <button type="button" className={styles.dockBtn} onClick={toggleMute} aria-label={muted ? "Unmute" : "Mute"}>
                  {muted || volume === 0 ? <VolumeX size={18} aria-hidden /> : <Volume2 size={18} aria-hidden />}
                </button>
                <input
                  type="range"
                  min={0}
                  max={1}
                  step={0.05}
                  value={muted ? 0 : volume}
                  aria-label="Volume"
                  onChange={(e) => {
                    const val = Number(e.target.value);
                    setVolume(val);
                    setMuted(val === 0);
                    if (videoRef.current) {
                      videoRef.current.volume = val;
                      videoRef.current.muted = val === 0;
                    }
                  }}
                />
              </div>
            </div>
          </div>

          <div className={styles.dock}>
            <button
              type="button"
              className={`${styles.dockBtn} ${captionsOn ? styles.dockBtnHighlight : ""}`}
              aria-label="Subtitles"
              title={captionsOn ? selectedSubtitleLabel : "Subtitles"}
              onClick={toggleCaptions}
            >
              <Captions size={18} strokeWidth={1.7} aria-hidden />
            </button>
            <button
              type="button"
              className={`${styles.dockBtn} ${settingsOpen ? styles.dockBtnActive : ""}`}
              aria-label="Settings"
              aria-expanded={settingsOpen}
              onClick={() => {
                setSettingsOpen((v) => !v);
                setSettingsPage("root");
                setShortcutsOpen(false);
              }}
            >
              <Settings size={17} strokeWidth={1.75} aria-hidden />
            </button>
            <button type="button" className={styles.dockBtn} onClick={() => void togglePiP()} aria-label="Picture in Picture">
              <PictureInPicture2 size={17} strokeWidth={1.7} aria-hidden />
            </button>
            <button type="button" className={styles.dockBtn} onClick={() => void toggleFullscreen()} aria-label={fullscreen ? "Exit fullscreen" : "Fullscreen"}>
              {fullscreen ? <Minimize size={17} strokeWidth={1.75} aria-hidden /> : <Maximize size={17} strokeWidth={1.75} aria-hidden />}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
