"use client";

import Image from "next/image";
import Link from "next/link";
import { ChevronDown, Info, Play } from "lucide-react";
import { useState, type CSSProperties } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { TitleLogo } from "@/features/catalog/components/title-logo";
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
        <div className={styles.titleGroup} key={title.id}>
          <TitleLogo title={title} className={styles.logo} />
          <div className={styles.metadata}>
            <span>{title.year}</span>
            <span aria-hidden="true">·</span>
            <span>{title.genres.join(" / ")}</span>
          </div>
          <div className={styles.actions}>
            <Link href={`/watch/${title.id}`} className={`${action.button} ${action.primary} ${styles.play}`}>
              <Play size={16} fill="currentColor" strokeWidth={1.4} aria-hidden /> Watch now
            </Link>
            <Link
              href={`/title/${title.id}`}
              className={`${action.button} ${action.secondary} ${action.icon}`}
              aria-label="Details"
              title="Details"
            >
              <Info size={19} strokeWidth={1.7} aria-hidden />
            </Link>
          </div>
        </div>
        <FeaturedPicker titles={titles} activeIndex={activeIndex} onSelect={setActiveIndex} />
      </div>
      <a href="#browse" className={styles.scroll} aria-label="Explore more" title="Explore more">
        <ChevronDown size={21} strokeWidth={1.5} aria-hidden />
      </a>
    </section>
  );
}
