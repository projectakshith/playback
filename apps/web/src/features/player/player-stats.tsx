"use client";

import { useEffect, useState, type RefObject } from "react";
import styles from "./custom-player.module.css";

export function PlayerStats({ videoRef, bitrate, source }: { videoRef: RefObject<HTMLVideoElement | null>; bitrate: number; source?: string }) {
  const [stats, setStats] = useState({ resolution: "—", buffer: 0, dropped: 0, total: 0, speed: 1 });
  useEffect(() => {
    const sample = () => {
      const video = videoRef.current;
      if (!video) return;
      let buffer = 0;
      for (let i = 0; i < video.buffered.length; i++) {
        if (video.buffered.start(i) <= video.currentTime && video.buffered.end(i) >= video.currentTime) buffer = video.buffered.end(i) - video.currentTime;
      }
      const quality = video.getVideoPlaybackQuality?.();
      setStats({ resolution: video.videoWidth ? `${video.videoWidth} × ${video.videoHeight}` : "—", buffer, dropped: quality?.droppedVideoFrames ?? 0, total: quality?.totalVideoFrames ?? 0, speed: video.playbackRate });
    };
    sample();
    const timer = window.setInterval(sample, 1000);
    return () => window.clearInterval(timer);
  }, [videoRef]);
  const rows = [["Source", source ?? "—"], ["Resolution", stats.resolution], ["Media bitrate", bitrate > 0 ? `${(bitrate / 1000).toFixed(1)} Mb/s` : "—"], ["Buffered ahead", `${stats.buffer.toFixed(1)} s`], ["Dropped frames", stats.total > 0 ? `${stats.dropped} / ${stats.total}` : "—"], ["Speed", `${stats.speed}×`]];
  return <dl className={styles.statsList}>{rows.map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl>;
}
