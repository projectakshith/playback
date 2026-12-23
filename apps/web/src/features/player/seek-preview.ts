"use client";

import { useEffect, useRef, useState, type RefObject } from "react";
import type { StreamSource } from "./types";

const BUCKET_SECONDS = 5;
const MAX_ENTRIES = 72;
function capture(video: HTMLVideoElement): string | null {
  if (!video.videoWidth || !video.videoHeight) return null;
  try {
    const canvas = document.createElement("canvas");
    canvas.width = 160;
    canvas.height = Math.round(160 * video.videoHeight / video.videoWidth);
    const context = canvas.getContext("2d");
    if (!context) return null;
    context.drawImage(video, 0, 0, canvas.width, canvas.height);
    return canvas.toDataURL("image/jpeg", 0.65);
  } catch { return null; }
}

/** Passive HLS thumbnails plus on-demand range seeks for progressive MP4. */
export function useSeekPreview(videoRef: RefObject<HTMLVideoElement | null>, source: StreamSource | undefined, target: number | null, offset: number, enabled: boolean) {
  const cache = useRef(new Map<number, string>());
  const [preview, setPreview] = useState<{ source: string; bucket: number; image: string } | null>(null);
  const sourceID = source ? `${source.id}|${source.url}|${offset}` : "";
  const bucket = target === null ? null : Math.max(0, Math.floor(target / BUCKET_SECONDS) * BUCKET_SECONDS);
  useEffect(() => {
    cache.current.clear();
    if (!enabled || !sourceID || source?.live) return;
    let blocked = false;
    const timer = window.setInterval(() => {
      const video = videoRef.current;
      if (blocked || !video || video.paused || video.readyState < 2) return;
      const key = Math.floor((video.currentTime + offset) / BUCKET_SECONDS) * BUCKET_SECONDS;
      if (cache.current.has(key)) return;
      const frame = capture(video);
      if (!frame) { blocked = true; return; }
      cache.current.set(key, frame);
      if (cache.current.size > MAX_ENTRIES) cache.current.delete(cache.current.keys().next().value!);
    }, 4000);
    return () => window.clearInterval(timer);
  }, [sourceID, source?.live, enabled, offset, videoRef]);

  useEffect(() => {
    if (!enabled || bucket === null || !source || source.live) return;
    let canceled = false;
    let secondary: HTMLVideoElement | null = null;
    let timeout: number | undefined;
    const release = () => {
      if (timeout !== undefined) window.clearTimeout(timeout);
      if (secondary) {
        secondary.pause();
        secondary.removeAttribute("src");
        secondary.load();
        secondary = null;
      }
    };
    const existing = cache.current.get(bucket);
    if (existing) {
      const timer = window.setTimeout(() => { if (!canceled) setPreview({ source: sourceID, bucket, image: existing }); }, 0);
      return () => { canceled = true; window.clearTimeout(timer); };
    }
    if (source.type !== "mp4" || offset !== 0) return;
    const timer = window.setTimeout(() => {
      const video = document.createElement("video");
      secondary = video;
      video.crossOrigin = "anonymous"; video.muted = true; video.preload = "metadata"; video.playsInline = true;
      video.addEventListener("loadedmetadata", () => { if (!canceled && Number.isFinite(video.duration)) video.currentTime = Math.min(bucket + 0.5, Math.max(0, video.duration - 0.5)); }, { once: true });
      video.addEventListener("seeked", () => {
        if (canceled) return;
        const frame = capture(video);
        if (frame) {
          cache.current.set(bucket, frame);
          if (cache.current.size > MAX_ENTRIES) cache.current.delete(cache.current.keys().next().value!);
          setPreview({ source: sourceID, bucket, image: frame });
        }
        release();
      }, { once: true });
      video.addEventListener("error", release, { once: true });
      timeout = window.setTimeout(release, 5000);
      video.src = source.url;
    }, 280);
    return () => { canceled = true; window.clearTimeout(timer); release(); };
  }, [source, sourceID, bucket, enabled, offset]);
  return enabled && preview?.source === sourceID && preview.bucket === bucket ? preview.image : null;
}
