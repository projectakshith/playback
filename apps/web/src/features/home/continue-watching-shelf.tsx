"use client";

import { useRef } from "react";
import Image from "next/image";
import Link from "next/link";
import { ChevronLeft, ChevronRight, Play, X } from "lucide-react";
import { useScrollFade } from "@/components/motion/use-scroll-fade";
import {
  formatRemaining,
  removeContinueWatching,
  useContinueWatching,
} from "@/features/player/continue-watching-store";
import styles from "./continue-watching-shelf.module.css";

export function ContinueWatchingShelf() {
  const items = useContinueWatching();
  const railRef = useRef<HTMLDivElement>(null);
  const { canLeft, canRight, maskStyle } = useScrollFade(railRef, String(items.length));

  if (!items.length) return null;

  const scrollRail = (dir: number) => {
    if (!railRef.current) return;
    railRef.current.scrollBy({ left: dir * Math.max(320, railRef.current.clientWidth * 0.72), behavior: "smooth" });
  };

  return (
    <section id="continue-watching" className={styles.section} aria-label="Continue watching">
      <div className={styles.header}>
        <h2>Continue watching</h2>
        <div className={styles.arrows}>
          <button
            type="button"
            className={styles.arrowBtn}
            aria-label="Scroll continue watching left"
            disabled={!canLeft}
            onClick={() => scrollRail(-1)}
          >
            <ChevronLeft size={16} strokeWidth={2} aria-hidden />
          </button>
          <button
            type="button"
            className={styles.arrowBtn}
            aria-label="Scroll continue watching right"
            disabled={!canRight}
            onClick={() => scrollRail(1)}
          >
            <ChevronRight size={16} strokeWidth={2} aria-hidden />
          </button>
        </div>
      </div>

      <div className={styles.rail} ref={railRef} style={maskStyle} data-lenis-prevent-horizontal>
        {items.map((item) => {
          const pct = Math.min(98, Math.max(3, (item.currentTime / item.duration) * 100));
          const episodeQuery = item.season ? `?season=${item.season}&episode=${item.episode ?? 1}` : "";
          return (
            <div key={`${item.id}-${item.episodeKey ?? ""}`} className={styles.card}>
              <Link href={`/watch/${item.id}${episodeQuery}`} className={styles.artworkLink}>
                <div className={styles.artwork}>
                  {item.artwork && (
                    <Image src={item.artwork} alt="" fill unoptimized sizes="(max-width: 700px) 78vw, 380px" />
                  )}
                  <span className={styles.playOverlay} aria-hidden="true">
                    <Play size={20} fill="currentColor" />
                  </span>
                  <div className={styles.progressTrack}>
                    <span className={styles.progressFill} style={{ width: `${pct}%` }} />
                  </div>
                </div>
                <div className={styles.info}>
                  <h3>{item.title}</h3>
                  <span>
                    {item.subtitle ? `${item.subtitle} · ` : ""}
                    {formatRemaining(item.currentTime, item.duration)}
                  </span>
                </div>
              </Link>
              <button
                type="button"
                className={styles.removeBtn}
                aria-label={`Remove ${item.title} from continue watching`}
                onClick={() => removeContinueWatching(item.id)}
              >
                <X size={14} strokeWidth={2} aria-hidden />
              </button>
            </div>
          );
        })}
      </div>
    </section>
  );
}
