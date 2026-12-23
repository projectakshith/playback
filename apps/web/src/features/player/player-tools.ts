"use client";

import { useCallback, useEffect, useRef, useState, type RefObject } from "react";

export type PicturePreset = "standard" | "cinema" | "vivid";
export const picturePresets: { id: PicturePreset; label: string; filter: string }[] = [
  { id: "standard", label: "Original", filter: "" },
  { id: "cinema", label: "Cinema", filter: "contrast(1.07) saturate(0.94)" },
  { id: "vivid", label: "Vivid", filter: "contrast(1.08) saturate(1.18)" },
];

export function pictureFilter(preset: PicturePreset, brightness: number): string | undefined {
  const filter = picturePresets.find((item) => item.id === preset)?.filter ?? "";
  return [brightness !== 100 ? `brightness(${brightness}%)` : "", filter].filter(Boolean).join(" ") || undefined;
}

// The player uses anonymous CORS for its media element. Only attach an audio
// graph after playable media and a running user-gesture AudioContext exist.
export function useAudioControls(videoRef: RefObject<HTMLVideoElement | null>) {
  const graph = useRef<{
    context: AudioContext;
    source: MediaElementAudioSourceNode;
    delay: DelayNode;
    gain: GainNode;
  } | null>(null);
  const [boosted, setBoosted] = useState(false);
  const [audioDelayMs, setAudioDelayMsState] = useState(0);
  const changing = useRef(false);

  const ensureGraph = useCallback(async () => {
    const video = videoRef.current;
    if (!video || video.readyState < HTMLMediaElement.HAVE_CURRENT_DATA) {
      throw new Error("Start playback before adjusting audio.");
    }
    let audio = graph.current;
    if (!audio) {
      if (typeof AudioContext === "undefined") {
        throw new Error("Audio processing is unavailable in this browser.");
      }
      const context = new AudioContext();
      try {
        await context.resume();
        const source = context.createMediaElementSource(video);
        const delay = context.createDelay(2.0);
        const gain = context.createGain();
        source.connect(delay).connect(gain).connect(context.destination);
        audio = { context, source, delay, gain };
        graph.current = audio;
      } catch (error) {
        await context.close().catch(() => {});
        throw error;
      }
    }
    if (audio.context.state === "suspended") await audio.context.resume();
    return audio;
  }, [videoRef]);

  const toggleBoost = useCallback(async () => {
    if (changing.current) return;
    changing.current = true;
    try {
      const audio = await ensureGraph();
      const next = !boosted;
      audio.gain.gain.setTargetAtTime(next ? 2 : 1, audio.context.currentTime, 0.04);
      setBoosted(next);
    } finally {
      changing.current = false;
    }
  }, [boosted, ensureGraph]);

  const setAudioDelayMs = useCallback(async (rawMs: number) => {
    const nextMs = Math.max(0, Math.min(1500, Math.round(rawMs / 25) * 25));
    setAudioDelayMsState(nextMs);
    if (nextMs === 0 && !graph.current) return;
    const audio = await ensureGraph();
    audio.delay.delayTime.setTargetAtTime(nextMs / 1000, audio.context.currentTime, 0.03);
  }, [ensureGraph]);

  useEffect(() => () => {
    const audio = graph.current;
    if (audio) {
      audio.source.disconnect();
      audio.delay.disconnect();
      audio.gain.disconnect();
      void audio.context.close();
      graph.current = null;
    }
  }, []);

  return { boosted, toggleBoost, audioDelayMs, setAudioDelayMs };
}

// Sample just 144 pixels at three frames per second, and update one CSS
// variable directly. Restricted media falls back to the player's accent.
export function useAmbientLight(videoRef: RefObject<HTMLVideoElement | null>, containerRef: RefObject<HTMLDivElement | null>, enabled: boolean, sourceID?: string) {
  useEffect(() => {
    const container = containerRef.current;
    if (!enabled || !container) return;
    const canvas = document.createElement("canvas");
    canvas.width = 16;
    canvas.height = 9;
    const context = canvas.getContext("2d", { willReadFrequently: true });
    let blocked = false;
    const sample = () => {
      const video = videoRef.current;
      if (blocked || !context || !video || video.paused || video.readyState < 2) return;
      try {
        context.drawImage(video, 0, 0, 16, 9);
        const data = context.getImageData(0, 0, 16, 9).data;
        let red = 0, green = 0, blue = 0, count = 0;
        for (let i = 0; i < data.length; i += 4) {
          if (data[i] + data[i + 1] + data[i + 2] < 24) continue;
          red += data[i]; green += data[i + 1]; blue += data[i + 2]; count++;
        }
        if (count > 0) container.style.setProperty("--ambient-color", `${Math.round(red/count)} ${Math.round(green/count)} ${Math.round(blue/count)}`);
      } catch { blocked = true; }
    };
    sample();
    const timer = window.setInterval(sample, 350);
    return () => { window.clearInterval(timer); container.style.removeProperty("--ambient-color"); };
  }, [enabled, sourceID, videoRef, containerRef]);
}

export async function saveVideoFrame(video: HTMLVideoElement | null, title: string): Promise<void> {
  if (!video || !video.videoWidth || !video.videoHeight) throw new Error("No video frame is available yet.");
  const canvas = document.createElement("canvas");
  canvas.width = video.videoWidth;
  canvas.height = video.videoHeight;
  const context = canvas.getContext("2d");
  if (!context) throw new Error("Frame capture is unavailable.");
  context.drawImage(video, 0, 0);
  const blob = await new Promise<Blob>((resolve, reject) => canvas.toBlob((value) => value ? resolve(value) : reject(new Error("Unable to capture this frame.")), "image/png"));
  const url = URL.createObjectURL(blob);
  const anchor = document.createElement("a");
  anchor.href = url;
  anchor.download = `${title.replace(/[^a-z0-9 -]/gi, "_")}-${Math.floor(video.currentTime)}s.png`;
  anchor.click();
  window.setTimeout(() => URL.revokeObjectURL(url), 1000);
}
