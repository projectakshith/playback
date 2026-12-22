"use client";

import { useRef, type ReactNode } from "react";
import Image from "next/image";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import { TitleLogo } from "./title-logo";
import { TitleMeta } from "./title-meta";
import { WatchlistButton } from "@/features/watchlist/watchlist-button";
import { gsap, isOpeningFilm, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import styles from "./title-scene.module.css";

interface TitleSceneProps {
  title: MediaTitle;
  related: MediaTitle[];
  backHref: string;
  backLabel: string;
  playControl: ReactNode;
  playLabel: string;
  status?: string;
}

export function TitleScene({ title, related, backHref, backLabel, playControl, playLabel, status }: TitleSceneProps) {
  const scene = useRef<HTMLElement>(null);

  useGSAP(() => {
    if (prefersReducedMotion() || isOpeningFilm()) return;
    const elements = scene.current?.querySelectorAll("[data-scene-reveal]");
    if (!elements?.length) return;

    gsap.fromTo(elements, { opacity: 0, y: 10 }, {
      opacity: 1,
      y: 0,
      duration: 0.66,
      stagger: 0.09,
      ease: motionEase,
      clearProps: "opacity,transform",
    });
  }, { scope: scene, dependencies: [title.id], revertOnUpdate: true });

  return (
    <main className={styles.scene} ref={scene}>
      <div className={styles.backdrop}>
        <Image
          src={title.artwork}
          alt=""
          fill
          priority
          unoptimized
          sizes="100vw"
          style={{ objectPosition: title.artworkPosition }}
        />
      </div>
      <div className={styles.shade} aria-hidden="true" />
      <div className={styles.inner}>
        <div className={styles.top} data-film-reveal="back">
          <Link href={backHref} className={styles.back}>
            <ArrowLeft size={17} strokeWidth={1.8} aria-hidden />
            <span>{backLabel}</span>
          </Link>
        </div>
        <div className={styles.controls}>
          <div className={styles.playArea} data-scene-reveal data-film-reveal="play">
            {playControl}
            <span className={styles.playLabel}>{playLabel}</span>
            {status && <span className={styles.status}>{status}</span>}
          </div>
          <div className={styles.watchlist} data-scene-reveal data-film-reveal="watchlist">
            <WatchlistButton titleId={title.id} />
          </div>
        </div>
        <div className={styles.lower}>
          <div className={styles.content} data-scene-reveal>
            <p className={styles.genres} data-film-reveal="genres">{title.genres.join(" / ")}</p>
            <TitleLogo title={title} className={styles.logo} />
            <div data-film-reveal="copy">
              <TitleMeta title={title} showGenres={false} />
              <p className={styles.synopsis}>{title.synopsis}</p>
            </div>
          </div>
          <section className={styles.related} aria-label="More to explore" data-scene-reveal>
            <div className={styles.relatedHeading} data-film-reveal="related">
              <h2>More to explore</h2>
              <span aria-hidden="true" />
            </div>
            <div className={styles.cards} data-lenis-prevent-horizontal data-film-reveal-cards>
              {related.map((item) => <MediaCard key={item.id} title={item} variant="poster" />)}
            </div>
          </section>
        </div>
      </div>
    </main>
  );
}
