"use client";

import Image from "next/image";
import Link from "next/link";
import { ChevronLeft, ChevronRight, Info, Play } from "lucide-react";
import { useState } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { TitleMeta } from "@/features/catalog/components/title-meta";
import { WatchlistButton } from "@/features/watchlist/watchlist-button";
import action from "@/components/ui/action.module.css";
import styles from "./featured-hero.module.css";

export function FeaturedHero({ titles }: { titles: MediaTitle[] }) {
  const [activeIndex, setActiveIndex] = useState(0);
  const title = titles[activeIndex];

  function move(direction: number) {
    setActiveIndex((index) => (index + direction + titles.length) % titles.length);
  }

  return (
    <section className={styles.hero} aria-label="Featured titles" aria-roledescription="carousel">
      <div className={styles.backdrop} key={title.id}>
        <Image src={title.artwork} alt="" fill priority unoptimized sizes="100vw" style={{ objectPosition: title.artworkPosition }} />
      </div>
      <div className={styles.shade} aria-hidden="true" />
      <div className={styles.content} key={`content-${title.id}`}>
        <p className={styles.eyebrow}><span /> Featured</p>
        <h1 className={styles.title}>
          {title.displayTitle ?? title.title}
          {title.subtitle && <span>{title.subtitle}</span>}
        </h1>
        <TitleMeta title={title} />
        <p className={styles.synopsis}>{title.synopsis}</p>
        <div className={styles.actions}>
          <Link href={`/watch/${title.id}`} className={`${action.button} ${action.primary}`}>
            <Play size={17} fill="currentColor" aria-hidden /> Watch now
          </Link>
          <Link href={`/title/${title.id}`} className={`${action.button} ${action.secondary}`}>
            <Info size={17} aria-hidden /> Details
          </Link>
          <WatchlistButton titleId={title.id} compact />
        </div>
      </div>
      <div className={styles.controls}>
        <div className={styles.dots} aria-label="Select featured title">
          {titles.map((item, index) => (
            <button
              key={item.id}
              className={styles.dot}
              aria-label={`Show ${item.title}`}
              aria-pressed={index === activeIndex}
              onClick={() => setActiveIndex(index)}
            />
          ))}
        </div>
        <div className={styles.arrows}>
          <button onClick={() => move(-1)} aria-label="Previous featured title"><ChevronLeft size={20} aria-hidden /></button>
          <button onClick={() => move(1)} aria-label="Next featured title"><ChevronRight size={20} aria-hidden /></button>
        </div>
      </div>
    </section>
  );
}
