"use client";

import Link from "next/link";
import { ChevronDown, Play } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { TitleLogo } from "@/features/catalog/components/title-logo";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { FeaturedPicker } from "./featured-picker";
import { CinematicBackdrop } from "./cinematic-backdrop";
import styles from "./featured-hero.module.css";

export function FeaturedHero({ titles }: { titles: MediaTitle[] }) {
  const [activeIndex, setActiveIndex] = useState(0);
  const title = titles[activeIndex];
  const stage = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const timeout = window.setTimeout(() => {
      for (const featured of titles.slice(1)) {
        for (const source of [featured.logo?.src, featured.transitionArtwork]) {
          if (!source) continue;
          const image = new window.Image();
          image.fetchPriority = "low";
          image.src = source;
        }
      }
    }, 250);
    return () => window.clearTimeout(timeout);
  }, [titles]);

  useGSAP(() => {
    if (prefersReducedMotion()) return;
    const logo = stage.current?.querySelector("[data-reveal-logo]");
    const controls = stage.current?.querySelectorAll("[data-reveal-control]");
    if (!logo || !controls?.length) return;

    gsap.timeline({ defaults: { ease: motionEase } })
      .fromTo(logo, {
        autoAlpha: 0,
        y: 12,
        scale: 0.98,
      }, {
        autoAlpha: 1,
        y: 0,
        scale: 1,
        duration: 0.82,
        clearProps: "transform,opacity,visibility",
      }, 0.08)
      .fromTo(controls, {
        autoAlpha: 0,
        y: 8,
      }, {
        autoAlpha: 1,
        y: 0,
        duration: 0.56,
        stagger: 0.07,
        clearProps: "transform,opacity,visibility",
      }, 0.28);
  }, { scope: stage, dependencies: [activeIndex], revertOnUpdate: true });

  return (
    <section className={styles.hero} data-film={title.id} aria-label="Featured titles" aria-roledescription="carousel">
      <CinematicBackdrop titles={titles} activeIndex={activeIndex} />
      <div className={styles.shade} aria-hidden="true" />
      <div className={styles.stage} ref={stage}>
        <div className={styles.titleGroup} key={title.id}>
          <Link
            href={`/title/${title.id}`}
            className={styles.titleLink}
            aria-label={`Details for ${title.title}`}
            title="View details"
            data-reveal-logo
          >
            <TitleLogo title={title} className={styles.logo} />
          </Link>
          <div className={styles.metadata} data-reveal-control>
            <span>{title.year}</span>
            <span aria-hidden="true">·</span>
            <span>{title.genres.join(" / ")}</span>
          </div>
          <Link
            href={`/watch/${title.id}`}
            className={styles.play}
            aria-label="Watch now"
            title="Watch now"
            data-reveal-control
          >
            <Play size={21} fill="currentColor" strokeWidth={1.4} aria-hidden />
          </Link>
        </div>
        <FeaturedPicker titles={titles} activeIndex={activeIndex} onSelect={setActiveIndex} />
      </div>
      <a href="#browse" className={styles.scroll} aria-label="Explore more" title="Explore more">
        <ChevronDown size={21} strokeWidth={1.5} aria-hidden />
      </a>
    </section>
  );
}
