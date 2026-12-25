"use client";

import { useEffect, useState, type RefObject } from "react";
import styles from "./custom-player.module.css";
import { aspectRatioLabel, formatBarsSummary, hasBakedBars, type VideoBars } from "./video-fit";

export function PlayerStats({
  videoRef,
  bitrate,
  source,
  zoomToFill = false,
  bakedBars = null,
}: {
  videoRef: RefObject<HTMLVideoElement | null>;
  bitrate: number;
  source?: string;
  zoomToFill?: boolean;
  bakedBars?: VideoBars | null;
}) {
  const [stats, setStats] = useState({ resolution: "—", width: 0, height: 0, buffer: 0, dropped: 0, total: 0, speed: 1 });
  useEffect(() => {
    const sample = () => {
      const video = videoRef.current;
      if (!video) return;
      let buffer = 0;
      for (let i = 0; i < video.buffered.length; i++) {
        if (video.buffered.start(i) <= video.currentTime && video.buffered.end(i) >= video.currentTime) buffer = video.buffered.end(i) - video.currentTime;
      }
      const quality = video.getVideoPlaybackQuality?.();
      setStats({
        resolution: video.videoWidth ? `${video.videoWidth} × ${video.videoHeight}` : "—",
        width: video.videoWidth,
        height: video.videoHeight,
        buffer,
        dropped: quality?.droppedVideoFrames ?? 0,
        total: quality?.totalVideoFrames ?? 0,
        speed: video.playbackRate,
      });
    };
    sample();
    const timer = window.setInterval(sample, 1000);
    return () => window.clearInterval(timer);
  }, [videoRef]);
  const frameAspect = aspectRatioLabel(stats.width, stats.height);
  const barsActive = hasBakedBars(bakedBars);
  const pictureAspect = barsActive && stats.width > 0 && bakedBars
    ? aspectRatioLabel(stats.width * (1 - bakedBars.left - bakedBars.right), stats.height * (1 - bakedBars.top - bakedBars.bottom))
    : frameAspect;
  const aspectValue = stats.width > 0
    ? barsActive ? `${frameAspect} frame · ${pictureAspect} picture` : frameAspect
    : "—";
  const fitValue = zoomToFill
    ? barsActive ? "Zoom to fill · bars trimmed" : "Zoom to fill"
    : "Fit (contain)";
  const rows = [
    ["Source", source ?? "—"],
    ["Resolution", stats.resolution],
    ["Aspect ratio", aspectValue],
    ["Black bars", formatBarsSummary(bakedBars)],
    ["Picture fit", fitValue],
    ["Media bitrate", bitrate > 0 ? `${(bitrate / 1000).toFixed(1)} Mb/s` : "—"],
    ["Buffered ahead", `${stats.buffer.toFixed(1)} s`],
    ["Dropped frames", stats.total > 0 ? `${stats.dropped} / ${stats.total}` : "—"],
    ["Speed", `${stats.speed}×`],
  ];
  return <dl className={styles.statsList}>{rows.map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>;
}
