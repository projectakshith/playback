"use client";

import { Bookmark } from "lucide-react";
import Link from "next/link";
import { catalog } from "@/features/catalog/catalog";
import { MediaCard } from "@/features/catalog/components/media-card";
import { useWatchlist } from "./watchlist-store";
import styles from "@/features/catalog/components/catalog-view.module.css";
import ownStyles from "./watchlist-view.module.css";
import action from "@/components/ui/action.module.css";

export function WatchlistView() {
  const saved = useWatchlist();
  const titles = saved.flatMap((id) => {
    const title = catalog.find((item) => item.id === id);
    return title ? [title] : [];
  });

  return (
    <main className={`page-shell ${styles.page}`}>
      <div className={styles.top}><h1>My list</h1></div>
      {titles.length ? (
        <div className={styles.grid}>
          {titles.map((title) => <MediaCard title={title} key={title.id} variant="poster" />)}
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
