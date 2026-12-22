"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type ChangeEvent, type DragEvent } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  Captions,
  Check,
  ChevronLeft,
  ChevronRight,
  FastForward,
  Keyboard,
  Maximize,
  Minimize,
  Pause,
  PictureInPicture2,
  Play,
  RotateCcw,
  RotateCw,
  Settings,
  Volume2,
  VolumeX,
  X,
} from "lucide-react";
import type { MediaTitle } from "@/features/catalog/types";
import type { PlaybackPlan, SubtitleTrack } from "./types";
import { srtToVttBlobUrl, useHlsPlayer } from "./use-hls-player";
import { saveWatchProgress } from "./continue-watching-store";
import styles from "./custom-player.module.css";

interface CustomPlayerProps {
  title: MediaTitle;
  plan: PlaybackPlan;
}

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
  { key: "M", action: "Mute / unmute" },
  { key: "F", action: "Fullscreen" },
  { key: "C", action: "Toggle captions" },
  { key: "Esc", action: "Close panel" },
];

function formatTime(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds < 0) return "0:00";
  const total = Math.floor(seconds);
  const h = Math.floor(total / 3600);
  const m = Math.floor((total % 3600) / 60);
  const s = total % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return h > 0 ? `${h}:${pad(m)}:${pad(s)}` : `${m}:${pad(s)}`;
}

export function CustomPlayer({ title, plan }: CustomPlayerProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const hideTimer = useRef<number | null>(null);
  const sleepTimer = useRef<number | null>(null);

  const [sourceIndex, setSourceIndex] = useState(0);
  const activeSource = plan.sources[sourceIndex];

  const {
    videoRef,
    qualities,
    activeQuality,
    setQuality,
    audioTracks,
    activeAudio,
    setAudioTrack,
    streamError,
  } = useHlsPlayer(activeSource);

  const [playing, setPlaying] = useState(false);
  const [buffering, setBuffering] = useState(false);
  const [currentTime, setCurrentTime] = useState(0);
  const [duration, setDuration] = useState(0);
  const [buffered, setBuffered] = useState(0);
  const [volume, setVolume] = useState(1);
  const [muted, setMuted] = useState(false);
  const [playbackRate, setPlaybackRate] = useState(1);
  const [brightness, setBrightness] = useState(100);
  const [sleepChoice, setSleepChoice] = useState(0); // 0 = off, >0 = mins, -1 = end of title
  const [fullscreen, setFullscreen] = useState(false);
  const [controlsVisible, setControlsVisible] = useState(true);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [settingsPage, setSettingsPage] = useState<"root" | "quality" | "speed" | "sleep" | "audio" | "source">("root");
  const [shortcutsOpen, setShortcutsOpen] = useState(false);
  const [hoverTime, setHoverTime] = useState<{ x: number; time: number } | null>(null);
  const [dragActive, setDragActive] = useState(false);
  const [customSub, setCustomSub] = useState<SubtitleTrack | null>(null);
  const [captionsOn, setCaptionsOn] = useState(false);

  const activeSkip = useMemo(() => {
    const ms = currentTime * 1000;
    return plan.skipSegments.find((seg) => ms >= seg.startMs && ms < seg.endMs - 500);
  }, [currentTime, plan.skipSegments]);

  const activeQualityLabel = useMemo(() => {
    if (activeQuality === -1) return "Auto";
    return qualities.find((q) => q.index === activeQuality)?.label ?? "Auto";
  }, [activeQuality, qualities]);

  const wakeControls = useCallback(() => {
    setControlsVisible(true);
    if (hideTimer.current) window.clearTimeout(hideTimer.current);
    hideTimer.current = window.setTimeout(() => {
      if (playing && !settingsOpen && !shortcutsOpen) setControlsVisible(false);
    }, 2800);
  }, [playing, settingsOpen, shortcutsOpen]);

  const togglePlay = useCallback(() => {
    const video = videoRef.current;
    if (!video) return;
    if (video.paused) {
      void video.play();
    } else {
      video.pause();
    }
    wakeControls();
  }, [videoRef, wakeControls]);

  const seekBy = useCallback((delta: number) => {
    const video = videoRef.current;
    if (!video) return;
    video.currentTime = Math.max(0, Math.min(video.duration || 0, video.currentTime + delta));
    wakeControls();
  }, [videoRef, wakeControls]);

  const toggleMute = useCallback(() => {
    const video = videoRef.current;
    if (!video) return;
    video.muted = !video.muted;
    setMuted(video.muted);
  }, [videoRef]);

  const toggleFullscreen = useCallback(async () => {
    if (!containerRef.current) return;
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
      setCaptionsOn(true);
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
    const onFsChange = () => setFullscreen(Boolean(document.fullscreenElement));
    document.addEventListener("fullscreenchange", onFsChange);
    return () => document.removeEventListener("fullscreenchange", onFsChange);
  }, []);

  useEffect(() => {
    const video = videoRef.current;
    if (!video) return;
    for (let i = 0; i < video.textTracks.length; i += 1) {
      video.textTracks[i].mode = captionsOn ? "showing" : "hidden";
    }
  }, [captionsOn, customSub, videoRef]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      if (target && ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName)) return;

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
        case "m":
          toggleMute();
          break;
        case "f":
          void toggleFullscreen();
          break;
        case "c":
          if (customSub) setCaptionsOn((prev) => !prev);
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
  }, [togglePlay, seekBy, toggleMute, toggleFullscreen, customSub]);

  const lastSavedBucketRef = useRef(-1);

  useEffect(() => {
    const artwork = title.images?.backdrop || title.artwork || title.poster || "";
    if (!artwork || duration <= 0 || currentTime < 10) return;
    const bucket = Math.floor(currentTime / 5);
    if (bucket === lastSavedBucketRef.current) return;
    lastSavedBucketRef.current = bucket;
    saveWatchProgress({
      id: title.id,
      title: title.title,
      kind: title.kind,
      artwork,
      currentTime,
      duration,
    });
  }, [currentTime, duration, title.id, title.title, title.kind, title.artwork, title.poster, title.images]);

  useEffect(() => {
    return () => {
      if (hideTimer.current) window.clearTimeout(hideTimer.current);
      if (sleepTimer.current) window.clearTimeout(sleepTimer.current);
      if (customSub?.url.startsWith("blob:")) URL.revokeObjectURL(customSub.url);
    };
  }, [customSub]);

  const progress = duration > 0 ? (currentTime / duration) * 100 : 0;
  const bufferPct = duration > 0 ? (buffered / duration) * 100 : 0;
  const eyebrow = `${title.kind === "movie" ? "MOVIE" : "SERIES"}${title.year > 0 ? ` · ${title.year}` : ""}`;

  return (
    <div
      ref={containerRef}
      className={`${styles.player} ${!controlsVisible && playing ? styles.hideCursor : ""}`}
      onMouseMove={wakeControls}
      onDragOver={(e) => { e.preventDefault(); setDragActive(true); }}
      onDragLeave={() => setDragActive(false)}
      onDrop={handleDrop}
    >
      {/* Only the video layer adjusts brightness so subtitles and UI stay crisp. */}
      <video
        ref={videoRef}
        className={styles.video}
        style={{ filter: brightness === 100 ? undefined : `brightness(${brightness}%)` }}
        playsInline
        preload="auto"
        poster={title.images?.heroOriginal ?? title.artwork}
        onClick={() => { setSettingsOpen(false); setShortcutsOpen(false); togglePlay(); }}
        onDoubleClick={() => void toggleFullscreen()}
        onPlay={() => { setPlaying(true); setMuted(videoRef.current?.muted ?? false); wakeControls(); }}
        onPause={() => { setPlaying(false); setControlsVisible(true); }}
        onVolumeChange={(e) => {
          setMuted(e.currentTarget.muted);
          setVolume(e.currentTarget.volume);
        }}
        onEnded={() => {
          setPlaying(false);
          if (sleepChoice === -1) setSleepChoice(0);
        }}
        onWaiting={() => setBuffering(true)}
        onCanPlay={() => setBuffering(false)}
        onTimeUpdate={(e) => {
          const v = e.currentTarget;
          setCurrentTime(v.currentTime);
          if (v.buffered.length > 0) {
            setBuffered(v.buffered.end(v.buffered.length - 1));
          }
        }}
        onLoadedMetadata={(e) => setDuration(e.currentTarget.duration)}
      >
        {customSub && (
          <track
            kind="subtitles"
            label={customSub.label}
            srcLang={customSub.language}
            src={customSub.url}
            default
          />
        )}
      </video>

      <input ref={fileInputRef} type="file" accept=".vtt,.srt" hidden onChange={handleFileInput} />

      {dragActive && <div className={styles.dropOverlay}>Drop .vtt or .srt subtitle file</div>}
      {buffering && <div className={styles.spinner} aria-label="Buffering" />}
      {streamError && <div className={styles.errorBanner}>{streamError}</div>}

      {/* Top chrome */}
      <div className={`${styles.chrome} ${styles.topBar} ${controlsVisible || !playing ? styles.visible : ""}`}>
        <div className={styles.titleBlock}>
          <Link href={`/title/${title.id}`} className={styles.roundIcon} aria-label="Back to title">
            <ArrowLeft size={17} strokeWidth={1.8} aria-hidden />
          </Link>
          <div className={styles.titleMeta}>
            <span className={styles.eyebrow}>{eyebrow}</span>
            <h1>{title.title}</h1>
          </div>
        </div>

        <div className={styles.topActions}>
          {plan.mode === "preview" && <span className={styles.statusChip}>HLS preview</span>}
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
            if (videoRef.current) videoRef.current.currentTime = activeSkip.endMs / 1000;
          }}
        >
          <FastForward size={15} aria-hidden />
          <span>Skip {activeSkip.type}</span>
        </button>
      )}

      {/* Center play trigger while paused */}
      {!playing && !buffering && (
        <button type="button" className={styles.centerPlay} onClick={togglePlay} aria-label="Play">
          <Play size={30} fill="currentColor" aria-hidden />
        </button>
      )}

      {/* Compact drill-in Settings sheet */}
      {settingsOpen && (
        <div className={styles.settingsPanel} role="dialog" aria-label="Playback settings">
          {settingsPage === "root" ? (
            <>
              <div className={styles.panelHead}>
                <span>Playback</span>
                <button type="button" onClick={() => setSettingsOpen(false)} aria-label="Close settings">
                  <X size={15} aria-hidden />
                </button>
              </div>

              <div className={styles.menuList}>
                {qualities.length > 0 && (
                  <button type="button" className={styles.menuRow} onClick={() => setSettingsPage("quality")}>
                    <span>Quality</span>
                    <span className={styles.menuValue}>{activeQualityLabel}<ChevronRight size={14} aria-hidden /></span>
                  </button>
                )}
                <button type="button" className={styles.menuRow} onClick={() => setSettingsPage("speed")}>
                  <span>Speed</span>
                  <span className={styles.menuValue}>{playbackRate === 1 ? "Normal" : `${playbackRate}×`}<ChevronRight size={14} aria-hidden /></span>
                </button>
                {audioTracks.length > 1 && (
                  <button type="button" className={styles.menuRow} onClick={() => setSettingsPage("audio")}>
                    <span>Audio</span>
                    <span className={styles.menuValue}>
                      {audioTracks.find((t) => t.id === activeAudio)?.name ?? "Default"}
                      <ChevronRight size={14} aria-hidden />
                    </span>
                  </button>
                )}
                <button type="button" className={styles.menuRow} onClick={() => setSettingsPage("sleep")}>
                  <span>Sleep timer</span>
                  <span className={styles.menuValue}>
                    {sleepOptions.find((o) => o.minutes === sleepChoice)?.label ?? "Off"}
                    <ChevronRight size={14} aria-hidden />
                  </span>
                </button>
                {plan.sources.length > 1 && (
                  <button type="button" className={styles.menuRow} onClick={() => setSettingsPage("source")}>
                    <span>Source</span>
                    <span className={styles.menuValue}>{activeSource?.type.toUpperCase()}<ChevronRight size={14} aria-hidden /></span>
                  </button>
                )}
                <button type="button" className={styles.menuRow} onClick={() => fileInputRef.current?.click()}>
                  <span>Subtitles</span>
                  <span className={styles.menuValue}>{customSub ? "Loaded" : "Add file"}<ChevronRight size={14} aria-hidden /></span>
                </button>
              </div>

              <div className={styles.sliderRow}>
                <div className={styles.sliderHead}>
                  <span>Exposure</span>
                  <em>{brightness}%</em>
                </div>
                <input
                  type="range"
                  min={60}
                  max={160}
                  step={5}
                  value={brightness}
                  aria-label="Exposure"
                  onChange={(e) => setBrightness(Number(e.target.value))}
                />
              </div>
            </>
          ) : (
            <>
              <div className={styles.panelHead}>
                <button type="button" className={styles.subBack} onClick={() => setSettingsPage("root")}>
                  <ChevronLeft size={16} aria-hidden />
                  <span>
                    {settingsPage === "quality" ? "Quality"
                      : settingsPage === "speed" ? "Speed"
                        : settingsPage === "sleep" ? "Sleep timer"
                          : settingsPage === "audio" ? "Audio"
                            : "Source"}
                  </span>
                </button>
                <button type="button" onClick={() => { setSettingsOpen(false); setSettingsPage("root"); }} aria-label="Close settings">
                  <X size={15} aria-hidden />
                </button>
              </div>

              <div className={styles.menuList}>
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

                {settingsPage === "sleep" && sleepOptions.map((opt) => (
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

                {settingsPage === "audio" && audioTracks.map((track) => (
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

                {settingsPage === "source" && plan.sources.map((src, idx) => (
                  <button
                    key={src.id}
                    type="button"
                    className={styles.optionRow}
                    onClick={() => { setSourceIndex(idx); setSettingsPage("root"); }}
                  >
                    <span>{src.label}</span>
                    {idx === sourceIndex && <Check size={15} aria-hidden />}
                  </button>
                ))}
              </div>
            </>
          )}
        </div>
      )}

      {/* Bottom timeline + grouped frosted docks */}
      <div className={`${styles.chrome} ${styles.bottomBar} ${controlsVisible || !playing ? styles.visible : ""}`}>
        <div className={styles.timelineRow}>
          <span className={styles.time}>{formatTime(currentTime)}</span>
          <div
            className={styles.timelineWrap}
            onMouseMove={(e) => {
              const rect = e.currentTarget.getBoundingClientRect();
              const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
              setHoverTime({ x: e.clientX - rect.left, time: ratio * duration });
            }}
            onMouseLeave={() => setHoverTime(null)}
            onClick={(e) => {
              if (!videoRef.current || duration <= 0) return;
              const rect = e.currentTarget.getBoundingClientRect();
              const ratio = Math.max(0, Math.min(1, (e.clientX - rect.left) / rect.width));
              videoRef.current.currentTime = ratio * duration;
            }}
          >
            {hoverTime && duration > 0 && (
              <span className={styles.hoverPill} style={{ left: hoverTime.x }}>
                {formatTime(hoverTime.time)}
              </span>
            )}
            <div className={styles.track}>
              <span className={styles.buffered} style={{ width: `${bufferPct}%` }} />
              {duration > 0 && plan.skipSegments.map((seg) => (
                <span
                  key={`${seg.type}-${seg.startMs}`}
                  className={styles.marker}
                  style={{
                    left: `${(seg.startMs / 1000 / duration) * 100}%`,
                    width: `${Math.max(0.6, ((seg.endMs - seg.startMs) / 1000 / duration) * 100)}%`,
                  }}
                />
              ))}
              <span className={styles.played} style={{ width: `${progress}%` }} />
              <span className={styles.thumb} style={{ left: `${progress}%` }} />
            </div>
          </div>
          <span className={styles.time}>{formatTime(duration)}</span>
        </div>

        <div className={styles.dockRow}>
          <div className={styles.leftDock}>
            <button type="button" className={styles.playToggle} onClick={togglePlay} aria-label={playing ? "Pause" : "Play"}>
              {playing ? <Pause size={18} fill="currentColor" aria-hidden /> : <Play size={18} fill="currentColor" aria-hidden />}
            </button>

            <div className={styles.dock}>
              <button type="button" className={styles.dockBtn} onClick={() => seekBy(-10)} aria-label="Back 10 seconds">
                <RotateCcw size={17} strokeWidth={1.8} aria-hidden />
              </button>
              <button type="button" className={styles.dockBtn} onClick={() => seekBy(10)} aria-label="Forward 10 seconds">
                <RotateCw size={17} strokeWidth={1.8} aria-hidden />
              </button>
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
              title={customSub ? customSub.label : "Load .vtt or .srt subtitles"}
              onClick={() => {
                if (customSub) setCaptionsOn((prev) => !prev);
                else fileInputRef.current?.click();
              }}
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
