"use client";

import Image from "next/image";
import Link from "next/link";
import { ArrowDown, Info, Play } from "lucide-react";
import { useState, type CSSProperties } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { TitleMeta } from "@/features/catalog/components/title-meta";
import { TitleLogo } from "@/features/catalog/components/title-logo";
import { WatchlistButton } from "@/features/watchlist/watchlist-button";
import { FeaturedPicker } from "./featured-picker";
import action from "@/components/ui/action.module.css";
import styles from "./featured-hero.module.css";

export function FeaturedHero({ titles }: { titles: MediaTitle[] }) {
  const [activeIndex, setActiveIndex] = useState(0);
  const title = titles[activeIndex];

  return (
    <section className={styles.hero} data-film={title.id} aria-label="Featured titles" aria-roledescription="carousel">
      <div className={styles.backdrop} key={title.id} style={{ "--desktop-position": title.artworkPosition ?? "center" } as CSSProperties}>
        <Image
          src={title.backdrop ?? title.artwork}
          alt=""
          fill
          priority
          unoptimized
          sizes="100vw"
        />
      </div>
      <div className={styles.shade} aria-hidden="true" />
      <div className={styles.stage}>
        <TitleLogo key={`logo-${title.id}`} title={title} className={styles.logo} />
        <div className={styles.content} key={`content-${title.id}`}>
          <div className={styles.category}>
            <span className={styles.categoryLine} />
            {title.genres.join("  /  ")}
          </div>
          <div className={styles.metadata}>
            <TitleMeta title={title} showGenres={false} />
          </div>
          <p className={styles.synopsis}>{title.synopsis}</p>
          <div className={styles.actions}>
            <Link href={`/watch/${title.id}`} className={`${action.button} ${action.primary} ${styles.play}`}>
              <Play size={17} fill="currentColor" strokeWidth={1.4} aria-hidden /> Watch now
            </Link>
            <Link href={`/title/${title.id}`} className={`${action.button} ${action.secondary}`}>
              <Info size={17} strokeWidth={1.7} aria-hidden /> Details
            </Link>
            <WatchlistButton titleId={title.id} compact />
          </div>
        </div>
        <div className={styles.selection}>
          <FeaturedPicker titles={titles} activeIndex={activeIndex} onSelect={setActiveIndex} />
        </div>
      </div>
      <div className={styles.bottom}>
        <a href="#browse" className={styles.scroll}><ArrowDown size={15} strokeWidth={1.6} aria-hidden /> Explore more</a>
        <span className={styles.bottomLine} aria-hidden="true" />
      </div>
    </section>
  );
}
