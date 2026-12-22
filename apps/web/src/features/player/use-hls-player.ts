"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import Hls from "hls.js";
import type { AudioOption, QualityOption, StreamSource } from "./types";

export function useHlsPlayer(source: StreamSource | undefined) {
  const videoRef = useRef<HTMLVideoElement>(null);
  const hlsRef = useRef<Hls | null>(null);

  const [qualities, setQualities] = useState<QualityOption[]>([]);
  const [activeQuality, setActiveQuality] = useState(-1);
  const [audioTracks, setAudioTracks] = useState<AudioOption[]>([]);
  const [activeAudio, setActiveAudio] = useState(0);
  const [streamError, setStreamError] = useState<string | null>(null);

  const sourceUrl = source?.url;
  const sourceType = source?.type;

  useEffect(() => {
    const video = videoRef.current;
    if (!video || !sourceUrl || !sourceType) return;

    hlsRef.current?.destroy();
    hlsRef.current = null;

    const resetTimer = window.setTimeout(() => {
      setStreamError(null);
      setQualities([]);
      setActiveQuality(-1);
      setAudioTracks([]);
      setActiveAudio(0);
    }, 0);

    if (sourceType === "hls" && Hls.isSupported()) {
      const hls = new Hls({
        enableWorker: true,
        lowLatencyMode: false,
        backBufferLength: 90,
        maxBufferLength: 30,
        capLevelToPlayerSize: false,
      });

      hlsRef.current = hls;
      hls.loadSource(sourceUrl);
      hls.attachMedia(video);

      hls.on(Hls.Events.MANIFEST_PARSED, () => {
        const levelOptions: QualityOption[] = hls.levels
          .map((level, index) => ({
            index,
            height: level.height,
            label: level.height ? `${level.height}p` : `Level ${index + 1}`,
          }))
          .sort((a, b) => b.height - a.height);

        setQualities([{ index: -1, label: "Auto", height: 0 }, ...levelOptions]);

        if (hls.audioTracks.length > 0) {
          setAudioTracks(
            hls.audioTracks.map((track, id) => ({
              id,
              name: track.name || track.lang || `Audio ${id + 1}`,
              lang: track.lang || "",
            })),
          );
          setActiveAudio(hls.audioTrack);
        }

        // Start playback automatically (falls back cleanly to paused if the browser blocks autoplay).
        void video.play().catch(() => {
          video.muted = true;
          void video.play().catch(() => {});
        });
      });

      hls.on(Hls.Events.ERROR, (_, data) => {
        if (!data.fatal) return;
        if (data.type === Hls.ErrorTypes.NETWORK_ERROR) {
          hls.startLoad();
        } else if (data.type === Hls.ErrorTypes.MEDIA_ERROR) {
          hls.recoverMediaError();
        } else {
          setStreamError("Unable to decode this stream.");
          hls.destroy();
        }
      });

      return () => {
        window.clearTimeout(resetTimer);
        hls.destroy();
        hlsRef.current = null;
      };
    }

    // Native HLS (Safari) or progressive MP4.
    video.src = sourceUrl;
    return () => {
      window.clearTimeout(resetTimer);
      video.removeAttribute("src");
      video.load();
    };
  }, [sourceUrl, sourceType]);

  const setQuality = useCallback((index: number) => {
    setActiveQuality(index);
    if (hlsRef.current) {
      hlsRef.current.currentLevel = index;
    }
  }, []);

  const setAudioTrack = useCallback((id: number) => {
    setActiveAudio(id);
    if (hlsRef.current) {
      hlsRef.current.audioTrack = id;
    }
  }, []);

  return {
    videoRef,
    qualities,
    activeQuality,
    setQuality,
    audioTracks,
    activeAudio,
    setAudioTrack,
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
