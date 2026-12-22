"use client";

import Link from "next/link";
import { ChevronDown } from "lucide-react";
import { useRef, useState } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { TitleLogo } from "@/features/catalog/components/title-logo";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { filmOpenTransition, sceneDuration } from "@/components/motion/tokens";
import { FeaturedPicker } from "./featured-picker";
import { CinematicBackdrop } from "./cinematic-backdrop";
import styles from "./featured-hero.module.css";

export function FeaturedHero({ titles }: { titles: MediaTitle[] }) {
  const [activeIndex, setActiveIndex] = useState(0);
  const stage = useRef<HTMLDivElement>(null);
  const previousIndex = useRef<number | null>(null);
  const transition = useRef<gsap.core.Timeline | null>(null);

  useGSAP(() => {
    const logos = Array.from(stage.current?.querySelectorAll<HTMLElement>("[data-reveal-logo]") ?? []);
    const incoming = logos[activeIndex];
    if (!incoming) return;
    transition.current?.kill();
    const previous = previousIndex.current;
    previousIndex.current = activeIndex;

    if (previous === null || previous === activeIndex || prefersReducedMotion()) {
      gsap.set(logos, { opacity: (index: number) => index === activeIndex ? 1 : 0, clearProps: "transform,filter" });
      return;
    }

    const direction = activeIndex > previous ? 1 : -1;
    const outgoing = logos.filter((logo) => logo !== incoming && Number(gsap.getProperty(logo, "opacity")) > 0);
    if (Number(gsap.getProperty(incoming, "opacity")) === 0) {
      gsap.set(incoming, { x: direction * 30, filter: "blur(6px)" });
    }

    const timeline = gsap.timeline({ defaults: { ease: motionEase } });
    if (outgoing.length) {
      timeline.to(outgoing, {
        opacity: 0, x: -direction * 30, filter: "blur(6px)", duration: sceneDuration * 0.65,
      }, 0);
    }
    transition.current = timeline.to(incoming, {
      opacity: 1, x: 0, filter: "blur(0px)", duration: sceneDuration * 0.78,
      clearProps: "transform,filter",
    }, sceneDuration * 0.22);
  }, { scope: stage, dependencies: [activeIndex] });

  return (
    <section className={styles.hero} aria-label="Featured titles" aria-roledescription="carousel">
      <CinematicBackdrop titles={titles} activeIndex={activeIndex} />
      <div className={styles.shade} aria-hidden="true" />
      <div className={styles.stage} ref={stage}>
        <div className={styles.titleGroup}>
          {titles.map((title, index) => (
            <Link
              key={title.id}
              href={`/title/${title.id}`}
              transitionTypes={[filmOpenTransition]}
              className={styles.titleLink}
              aria-label={`Details for ${title.title}`}
              aria-hidden={index !== activeIndex}
              tabIndex={index === activeIndex ? 0 : -1}
              title="View details"
              data-reveal-logo
              data-active={index === activeIndex ? "true" : undefined}
            >
              <TitleLogo title={title} className={styles.logo} />
            </Link>
          ))}
        </div>
        <FeaturedPicker titles={titles} activeIndex={activeIndex} onSelect={setActiveIndex} />
      </div>
      <a href="#browse" className={styles.scroll} aria-label="Explore more" title="Explore more">
        <ChevronDown size={21} strokeWidth={1.5} aria-hidden />
      </a>
    </section>
  );
}
