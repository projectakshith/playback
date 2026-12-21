"use client";

import Link from "next/link";
import { useRef } from "react";
import { ArrowUpRight } from "lucide-react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import styles from "./media-shelf.module.css";

interface MediaShelfProps {
  heading: string;
  titles: MediaTitle[];
  href?: string;
}

export function MediaShelf({ heading, titles, href }: MediaShelfProps) {
  const shelf = useRef<HTMLElement>(null);
  const items = useRef<HTMLDivElement>(null);

  useGSAP(() => {
    if (!shelf.current || !items.current || prefersReducedMotion()) return;

    gsap.fromTo(Array.from(items.current.children), {
      opacity: 0.32,
      y: 18,
    }, {
      opacity: 1,
      y: 0,
      duration: 0.66,
      stagger: 0.075,
      ease: motionEase,
      clearProps: "transform,opacity",
      scrollTrigger: {
        trigger: shelf.current,
        start: "top 90%",
        once: true,
      },
    });
  }, { scope: shelf });

  return (
    <section className={styles.shelf} aria-label={heading} ref={shelf}>
      <div className={styles.heading}>
        <h2>{heading}</h2>
        {href && <Link href={href} className={styles.link}>View all <ArrowUpRight size={15} aria-hidden /></Link>}
      </div>
      <div
        className={styles.items}
        data-pair={titles.length === 2 ? "true" : undefined}
        data-lenis-prevent-horizontal
        ref={items}
      >
        {titles.map((title) => <MediaCard key={title.id} title={title} />)}
      </div>
    </section>
  );
}
