"use client";

import Link from "next/link";
import { useRef } from "react";
import { ArrowUpRight, ChevronLeft, ChevronRight } from "lucide-react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { useScrollFade } from "@/components/motion/use-scroll-fade";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import styles from "./media-shelf.module.css";

interface MediaShelfProps {
  id?: string;
  heading: string;
  titles: MediaTitle[];
  href?: string;
  variant?: "landscape" | "poster" | "ranked";
}

export function MediaShelf({ id, heading, titles, href, variant = "landscape" }: MediaShelfProps) {
  const shelf = useRef<HTMLElement>(null);
  const track = useRef<HTMLDivElement>(null);
  const { canLeft, canRight, maskStyle } = useScrollFade(track);

  useGSAP(() => {
    if (!shelf.current || !track.current || prefersReducedMotion()) return;

    const head = shelf.current.querySelector("[data-shelf-head]");
    const cards = Array.from(track.current.children).slice(0, 8);
    const tl = gsap.timeline({
      scrollTrigger: {
        trigger: shelf.current,
        start: "top 92%",
        once: true,
      },
    });

    if (head) {
      tl.fromTo(
        head,
        { opacity: 0, y: 14, filter: "blur(6px)" },
        { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.8, ease: motionEase, clearProps: "transform,opacity,filter" },
        0,
      );
    }
    tl.fromTo(
      cards,
      { opacity: 0, y: 22, filter: "blur(8px)" },
      {
        opacity: 1,
        y: 0,
        filter: "blur(0px)",
        duration: 0.92,
        stagger: 0.055,
        ease: motionEase,
        clearProps: "transform,opacity,filter",
      },
      0.08,
    );
  }, { scope: shelf });

  const scrollTrack = (direction: number) => {
    if (!track.current) return;
    const distance = Math.max(320, track.current.clientWidth * 0.72);
    track.current.scrollBy({ left: direction * distance, behavior: "smooth" });
  };

  return (
    <section id={id} className={styles.shelf} aria-label={heading} ref={shelf}>
      <div className={styles.heading} data-shelf-head>
        <div className={styles.titleRow}>
          <h2>{heading}</h2>
          <span className={styles.rule} aria-hidden="true" />
        </div>
        {href && (
          <Link href={href} className={styles.link}>
            View all <ArrowUpRight size={14} strokeWidth={1.8} aria-hidden />
          </Link>
        )}
      </div>

      <div className={styles.railWrap}>
        {canLeft && (
          <button
            type="button"
            className={`${styles.navButton} ${styles.prev}`}
            aria-label={`Scroll ${heading} left`}
            onClick={() => scrollTrack(-1)}
          >
            <ChevronLeft size={20} strokeWidth={1.8} aria-hidden />
          </button>
        )}

        <div
          className={`${styles.track} ${styles[variant]}`}
          style={maskStyle}
          data-lenis-prevent-horizontal
          ref={track}
        >
          {titles.map((title, index) => (
            <MediaCard
              key={title.id}
              title={title}
              variant={variant === "landscape" ? "landscape" : "poster"}
              rank={variant === "ranked" ? index + 1 : undefined}
            />
          ))}
        </div>

        {canRight && (
          <button
            type="button"
            className={`${styles.navButton} ${styles.next}`}
            aria-label={`Scroll ${heading} right`}
            onClick={() => scrollTrack(1)}
          >
            <ChevronRight size={20} strokeWidth={1.8} aria-hidden />
          </button>
        )}
      </div>
    </section>
  );
}
