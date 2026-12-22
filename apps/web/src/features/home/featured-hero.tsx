"use client";

import Link from "next/link";
import { ChevronDown } from "lucide-react";
import { useCallback, useEffect, useRef, useState, type PointerEvent } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { TitleLogo } from "@/features/catalog/components/title-logo";
import { crossfadeEase, gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { filmOpenTransition, sceneDuration } from "@/components/motion/tokens";
import { FeaturedPicker } from "./featured-picker";
import { CinematicBackdrop } from "./cinematic-backdrop";
import styles from "./featured-hero.module.css";

export function FeaturedHero({ titles }: { titles: MediaTitle[] }) {
  const [activeIndex, setActiveIndex] = useState(0);
  const hero = useRef<HTMLElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const previousIndex = useRef<number | null>(null);
  const transition = useRef<gsap.core.Timeline | null>(null);
  const swipeStart = useRef<{ x: number; y: number } | null>(null);

  const stepTitle = useCallback((delta: number) => {
    setActiveIndex((current) => (current + delta + titles.length) % titles.length);
  }, [titles.length]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.metaKey || event.ctrlKey || event.altKey) return;
      const target = event.target as HTMLElement | null;
      if (target && ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName)) return;
      if (event.key === "ArrowRight") stepTitle(1);
      if (event.key === "ArrowLeft") stepTitle(-1);
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [stepTitle]);

  const handlePointerDown = (event: PointerEvent<HTMLElement>) => {
    if (event.pointerType === "mouse" && event.button !== 0) return;
    swipeStart.current = { x: event.clientX, y: event.clientY };
  };

  const handlePointerUp = (event: PointerEvent<HTMLElement>) => {
    if (!swipeStart.current) return;
    const dx = event.clientX - swipeStart.current.x;
    const dy = event.clientY - swipeStart.current.y;
    swipeStart.current = null;
    if (Math.abs(dx) > 52 && Math.abs(dx) > Math.abs(dy) * 1.4) {
      stepTitle(dx < 0 ? 1 : -1);
    }
  };

  // Gentle scroll-linked parallax depth between the backdrop, title stage, and chevron.
  useGSAP(() => {
    if (!hero.current || prefersReducedMotion()) return;

    const parallax = hero.current.querySelector("[data-backdrop-parallax]");
    const stageEl = hero.current.querySelector("[data-hero-stage]");
    const scrollHint = hero.current.querySelector("[data-hero-scroll]");

    const scrollTimeline = gsap.timeline({
      defaults: { ease: "none" },
      scrollTrigger: {
        trigger: hero.current,
        start: "top top",
        end: "bottom top",
        scrub: 0.35,
      },
    });

    if (parallax) scrollTimeline.to(parallax, { yPercent: 8, scale: 1.18 }, 0);
    if (stageEl) scrollTimeline.to(stageEl, { y: -56, opacity: 0.1 }, 0);
    if (scrollHint) scrollTimeline.to(scrollHint, { y: 12, opacity: 0 }, 0);
  }, { scope: hero });

  // Calm, dreamy optical melt for the title logo.
  useGSAP(() => {
    const logos = Array.from(stage.current?.querySelectorAll<HTMLElement>("[data-reveal-logo]") ?? []);
    const incoming = logos[activeIndex];
    if (!incoming) return;
    transition.current?.kill();

    const previous = previousIndex.current;
    previousIndex.current = activeIndex;

    if (previous === null || previous === activeIndex || prefersReducedMotion()) {
      gsap.set(logos, {
        opacity: (index: number) => (index === activeIndex ? 1 : 0),
        x: 0,
        y: 0,
        scale: 1,
        clearProps: "filter",
      });
      return;
    }

    const direction = activeIndex > previous ? 1 : -1;
    const outgoing = logos.filter(
      (logo) => logo !== incoming && Number(gsap.getProperty(logo, "opacity")) > 0.01,
    );

    if (Number(gsap.getProperty(incoming, "opacity")) <= 0.01) {
      gsap.set(incoming, { x: direction * 26, y: 0, scale: 1, opacity: 0, filter: "blur(7px)" });
    }

    const timeline = gsap.timeline();
    if (outgoing.length) {
      timeline.to(outgoing, {
        opacity: 0,
        x: -direction * 26,
        filter: "blur(7px)",
        duration: sceneDuration * 0.56,
        ease: crossfadeEase,
        overwrite: "auto",
      }, 0);
    }

    transition.current = timeline.to(incoming, {
      opacity: 1,
      x: 0,
      y: 0,
      scale: 1,
      filter: "blur(0px)",
      duration: sceneDuration * 0.78,
      ease: motionEase,
      overwrite: "auto",
      clearProps: "filter",
    }, sceneDuration * 0.2);
  }, { scope: stage, dependencies: [activeIndex] });

  return (
    <section
      className={styles.hero}
      ref={hero}
      aria-label="Featured titles"
      aria-roledescription="carousel"
      onPointerDown={handlePointerDown}
      onPointerUp={handlePointerUp}
      onPointerCancel={() => { swipeStart.current = null; }}
    >
      <CinematicBackdrop titles={titles} activeIndex={activeIndex} />
      <div className={styles.shade} aria-hidden="true" />
      <div className={styles.stage} ref={stage} data-hero-stage>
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
        <div data-hero-picker>
          <FeaturedPicker titles={titles} activeIndex={activeIndex} onSelect={setActiveIndex} />
        </div>
      </div>
      <a href="#browse" className={styles.scroll} data-hero-scroll aria-label="Explore more" title="Explore more">
        <ChevronDown size={21} strokeWidth={1.5} aria-hidden />
      </a>
    </section>
  );
}
