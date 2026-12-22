"use client";

import { useCallback, useEffect, useMemo, useRef, useState, type ChangeEvent, type DragEvent } from "react";
import Link from "next/link";
import {
  ArrowLeft,
  Captions,
  FastForward,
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
} from "lucide-react";
import type { MediaTitle } from "@/features/catalog/types";
import type { PlaybackPlan, SubtitleTrack } from "./types";
import { srtToVttBlobUrl, useHlsPlayer } from "./use-hls-player";
import styles from "./custom-player.module.css";

interface CustomPlayerProps {
  title: MediaTitle;
  plan: PlaybackPlan;
}

const speeds = [0.75, 1, 1.25, 1.5, 2];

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
  const [fullscreen, setFullscreen] = useState(false);
  const [controlsVisible, setControlsVisible] = useState(true);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [hoverTime, setHoverTime] = useState<{ x: number; time: number } | null>(null);
  const [dragActive, setDragActive] = useState(false);
  const [customSub, setCustomSub] = useState<SubtitleTrack | null>(null);
  const [captionsOn, setCaptionsOn] = useState(false);

  const activeSkip = useMemo(() => {
    const ms = currentTime * 1000;
    return plan.skipSegments.find((seg) => ms >= seg.startMs && ms < seg.endMs - 500);
  }, [currentTime, plan.skipSegments]);

  const wakeControls = useCallback(() => {
    setControlsVisible(true);
    if (hideTimer.current) window.clearTimeout(hideTimer.current);
    hideTimer.current = window.setTimeout(() => {
      if (playing && !settingsOpen) setControlsVisible(false);
    }, 2800);
  }, [playing, settingsOpen]);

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

  // Keyboard shortcuts matching P-Stream / modern cinema players.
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
          break;
        default:
          break;
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [togglePlay, seekBy, toggleMute, toggleFullscreen, customSub]);

  useEffect(() => {
    return () => {
      if (hideTimer.current) window.clearTimeout(hideTimer.current);
      if (customSub?.url.startsWith("blob:")) URL.revokeObjectURL(customSub.url);
    };
  }, [customSub]);

  const progress = duration > 0 ? (currentTime / duration) * 100 : 0;
  const bufferPct = duration > 0 ? (buffered / duration) * 100 : 0;

  return (
    <div
      ref={containerRef}
      className={`${styles.player} ${!controlsVisible && playing ? styles.hideCursor : ""}`}
      onMouseMove={wakeControls}
      onDragOver={(e) => { e.preventDefault(); setDragActive(true); }}
      onDragLeave={() => setDragActive(false)}
      onDrop={handleDrop}
    >
      <video
        ref={videoRef}
        className={styles.video}
        playsInline
        poster={title.images?.heroOriginal ?? title.artwork}
        onClick={() => { setSettingsOpen(false); togglePlay(); }}
        onDoubleClick={() => void toggleFullscreen()}
        onPlay={() => { setPlaying(true); wakeControls(); }}
        onPause={() => { setPlaying(false); setControlsVisible(true); }}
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

      <input
        ref={fileInputRef}
        type="file"
        accept=".vtt,.srt"
        hidden
        onChange={handleFileInput}
      />

      {dragActive && (
        <div className={styles.dropOverlay}>Drop .vtt or .srt subtitle file</div>
      )}

      {buffering && <div className={styles.spinner} aria-label="Buffering" />}
      {streamError && <div className={styles.errorBanner}>{streamError}</div>}

      {/* Top overlay bar */}
      <div className={`${styles.chrome} ${styles.topBar} ${controlsVisible || !playing ? styles.visible : ""}`}>
        <Link href={`/title/${title.id}`} className={styles.backBtn}>
          <ArrowLeft size={16} strokeWidth={1.8} aria-hidden />
          <span>{title.title}</span>
        </Link>
        {plan.mode === "preview" && (
          <span className={styles.demoBadge}>Ad-free HLS preview · public test stream</span>
        )}
      </div>

      {/* Skip intro / credits pill */}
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

      {/* Center play trigger when paused */}
      {!playing && !buffering && (
        <button type="button" className={styles.centerPlay} onClick={togglePlay} aria-label="Play">
          <Play size={34} fill="currentColor" aria-hidden />
        </button>
      )}

      {/* Bottom controls */}
      <div className={`${styles.chrome} ${styles.bottomBar} ${controlsVisible || !playing ? styles.visible : ""}`}>
        {/* Seek timeline with buffered bar & skip-segment markers */}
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

        <div className={styles.controlRow}>
          <div className={styles.group}>
            <button type="button" className={styles.btn} onClick={togglePlay} aria-label={playing ? "Pause" : "Play"}>
              {playing ? <Pause size={20} fill="currentColor" aria-hidden /> : <Play size={20} fill="currentColor" aria-hidden />}
            </button>
            <button type="button" className={styles.btn} onClick={() => seekBy(-10)} aria-label="Back 10 seconds">
              <RotateCcw size={18} strokeWidth={1.8} aria-hidden />
            </button>
            <button type="button" className={styles.btn} onClick={() => seekBy(10)} aria-label="Forward 10 seconds">
              <RotateCw size={18} strokeWidth={1.8} aria-hidden />
            </button>
            <div className={styles.volumeWrap}>
              <button type="button" className={styles.btn} onClick={toggleMute} aria-label={muted ? "Unmute" : "Mute"}>
                {muted || volume === 0 ? <VolumeX size={19} aria-hidden /> : <Volume2 size={19} aria-hidden />}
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
            <span className={styles.time}>
              {formatTime(currentTime)} <span>/ {formatTime(duration)}</span>
            </span>
          </div>

          <div className={styles.group}>
            <button
              type="button"
              className={`${styles.btn} ${captionsOn ? styles.activeBtn : ""}`}
              aria-label="Load or toggle subtitles"
              title="Subtitles (.vtt / .srt)"
              onClick={() => {
                if (customSub) setCaptionsOn((prev) => !prev);
                else fileInputRef.current?.click();
              }}
            >
              <Captions size={19} aria-hidden />
            </button>

            <div className={styles.settingsWrap}>
              <button
                type="button"
                className={styles.btn}
                aria-label="Playback settings"
                aria-expanded={settingsOpen}
                onClick={() => setSettingsOpen((prev) => !prev)}
              >
                <Settings size={18} aria-hidden />
              </button>

              {settingsOpen && (
                <div className={styles.menu} role="menu">
                  {plan.sources.length > 1 && (
                    <div className={styles.menuSection}>
                      <span>Source</span>
                      {plan.sources.map((src, idx) => (
                        <button
                          key={src.id}
                          type="button"
                          aria-pressed={idx === sourceIndex}
                          onClick={() => { setSourceIndex(idx); setSettingsOpen(false); }}
                        >
                          {src.label}
                        </button>
                      ))}
                    </div>
                  )}

                  {qualities.length > 0 && (
                    <div className={styles.menuSection}>
                      <span>Quality</span>
                      <div className={styles.chipRow}>
                        {qualities.map((q) => (
                          <button
                            key={q.index}
                            type="button"
                            aria-pressed={q.index === activeQuality}
                            onClick={() => setQuality(q.index)}
                          >
                            {q.label}
                          </button>
                        ))}
                      </div>
                    </div>
                  )}

                  {audioTracks.length > 1 && (
                    <div className={styles.menuSection}>
                      <span>Audio</span>
                      <div className={styles.chipRow}>
                        {audioTracks.map((track) => (
                          <button
                            key={track.id}
                            type="button"
                            aria-pressed={track.id === activeAudio}
                            onClick={() => setAudioTrack(track.id)}
                          >
                            {track.name}
                          </button>
                        ))}
                      </div>
                    </div>
                  )}

                  <div className={styles.menuSection}>
                    <span>Speed</span>
                    <div className={styles.chipRow}>
                      {speeds.map((rate) => (
                        <button
                          key={rate}
                          type="button"
                          aria-pressed={rate === playbackRate}
                          onClick={() => changeSpeed(rate)}
                        >
                          {rate}×
                        </button>
                      ))}
                    </div>
                  </div>

                  <div className={styles.menuSection}>
                    <span>Subtitles</span>
                    <button type="button" onClick={() => fileInputRef.current?.click()}>
                      {customSub ? `Replace: ${customSub.label}` : "Load local .vtt / .srt"}
                    </button>
                  </div>
                </div>
              )}
            </div>

            <button type="button" className={styles.btn} onClick={() => void togglePiP()} aria-label="Picture in Picture">
              <PictureInPicture2 size={18} aria-hidden />
            </button>
            <button type="button" className={styles.btn} onClick={() => void toggleFullscreen()} aria-label={fullscreen ? "Exit fullscreen" : "Fullscreen"}>
              {fullscreen ? <Minimize size={18} aria-hidden /> : <Maximize size={18} aria-hidden />}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
