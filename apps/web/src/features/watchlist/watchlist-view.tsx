"use client";

import { useEffect, useRef, useState } from "react";
import { Bookmark } from "lucide-react";
import Link from "next/link";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { SegmentLoader } from "@/components/ui/segment-loader";
import { MediaCard } from "@/features/catalog/components/media-card";
import type { MediaTitle } from "@/features/catalog/types";
import { useWatchlist } from "./watchlist-store";
import styles from "@/features/catalog/components/catalog-view.module.css";
import ownStyles from "./watchlist-view.module.css";
import action from "@/components/ui/action.module.css";

const API_BASE = (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/$/, "");

export function WatchlistView() {
  const saved = useWatchlist();
  const [loaded, setLoaded] = useState<Record<string, MediaTitle>>({});
  const pageRef = useRef<HTMLElement>(null);

  useGSAP(() => {
    if (!pageRef.current || prefersReducedMotion()) return;
    gsap.fromTo(
      pageRef.current.children,
      { opacity: 0, y: 14 },
      { opacity: 1, y: 0, duration: 0.72, stagger: 0.065, ease: motionEase, clearProps: "opacity,transform" },
    );
  }, { scope: pageRef });

  useEffect(() => {
    const missing = saved.filter((id) => !(id in loaded));
    if (!missing.length) return;

    let active = true;
    Promise.all(
      missing.map(async (id) => {
        try {
          const response = await fetch(`${API_BASE}/api/titles/${encodeURIComponent(id)}`);
          if (!response.ok) return null;
          const data = (await response.json()) as { title?: MediaTitle };
          return data.title ? ([id, data.title] as const) : null;
        } catch {
          return null;
        }
      }),
    ).then((entries) => {
      if (!active) return;
      setLoaded((prev) => {
        const next = { ...prev };
        for (const entry of entries) {
          if (entry) next[entry[0]] = entry[1];
        }
        return next;
      });
    });

    return () => { active = false; };
  }, [saved, loaded]);

  const titles = saved.flatMap((id) => (loaded[id] ? [loaded[id]] : []));
  const loading = saved.length > 0 && titles.length === 0;

  return (
    <main className={`page-shell ${styles.page}`} ref={pageRef}>
      <div className={styles.top}><h1>My list</h1></div>
      {titles.length ? (
        <div className={styles.grid}>
          {titles.map((title) => <MediaCard title={title} key={title.id} variant="poster" />)}
        </div>
      ) : loading ? (
        <div className={ownStyles.empty}>
          <SegmentLoader size="md" label="Loading your list" />
        </div>
      ) : (
        <div className={ownStyles.empty}>
          <Bookmark size={32} strokeWidth={1.4} aria-hidden />
          <h2>Your list is empty</h2>
          <p>Save movies and shows to watch later.</p>
          <Link className={`${action.button} ${action.primary}`} href="/">Explore Playback</Link>
        </div>
      )}
    </main>
  );
}
