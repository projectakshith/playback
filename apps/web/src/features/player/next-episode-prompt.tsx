"use client";
import { useEffect, useState } from "react";
import type { NextEpisode } from "./next-episode";
import styles from "./custom-player.module.css";
export function NextEpisodePrompt({ next, onPlay, onCancel }: { next: NextEpisode; onPlay: () => void; onCancel: () => void }) {
  const [seconds, setSeconds] = useState(8);
  useEffect(() => {
    const deadline = Date.now() + 8000;
    const interval = window.setInterval(() => setSeconds(Math.max(0, Math.ceil((deadline-Date.now())/1000))), 250);
    const timer = window.setTimeout(onPlay, 8000);
    return () => { window.clearInterval(interval); window.clearTimeout(timer); };
  }, [onPlay]);
  return <div className={styles.nextEpisode} role="status"><span>UP NEXT · S{next.season} E{next.episode}</span><strong>{next.name}</strong><p>Starting in {seconds}s</p><div><button onClick={onPlay}>Play next</button><button onClick={onCancel}>Cancel</button></div></div>;
}
