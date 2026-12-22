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

const SLIDE_INTERVAL_MS = 7000;

export function FeaturedHero({ titles }: { titles: MediaTitle[] }) {
  const [activeIndex, setActiveIndex] = useState(0);
  const [paused, setPaused] = useState(false);
  const [tabHidden, setTabHidden] = useState(false);
  const [readySlides, setReadySlides] = useState<Record<number, boolean>>({});
  const hero = useRef<HTMLElement>(null);
  const stage = useRef<HTMLDivElement>(null);
  const previousIndex = useRef<number | null>(null);
  const transition = useRef<gsap.core.Timeline | null>(null);
  const swipeStart = useRef<{ x: number; y: number } | null>(null);

  const selectIndex = useCallback((nextIndex: number) => {
    setActiveIndex(nextIndex);
  }, []);

  const stepTitle = useCallback((delta: number) => {
    if (titles.length <= 1) return;
    setActiveIndex((current) => (current + delta + titles.length) % titles.length);
  }, [titles.length]);

  const handleActiveReady = useCallback((index: number) => {
    setReadySlides((prev) => (prev[index] ? prev : { ...prev, [index]: true }));
  }, []);

  const activeReady = Boolean(readySlides[activeIndex]);

  useEffect(() => {
    const onVisibility = () => setTabHidden(document.hidden);
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);

  // Auto-advance slideshow only when active slide is loaded, visible, and user isn't hovering/focusing.
  const autoplayPaused = paused || tabHidden || !activeReady || titles.length <= 1;
  useEffect(() => {
    if (autoplayPaused || prefersReducedMotion()) return;
    const timer = window.setTimeout(() => stepTitle(1), SLIDE_INTERVAL_MS);
    return () => window.clearTimeout(timer);
  }, [activeIndex, autoplayPaused, stepTitle]);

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

  // Smoothed cursor-linked parallax separating the backdrop and title logo.
  useGSAP(() => {
    if (!hero.current || prefersReducedMotion()) return;
    if (!window.matchMedia("(hover: hover) and (pointer: fine)").matches) return;

    const backdropCursor = hero.current.querySelector<HTMLElement>("[data-backdrop-cursor]");
    const logoCursor = hero.current.querySelector<HTMLElement>("[data-logo-cursor]");
    if (!backdropCursor || !logoCursor) return;

    gsap.set(backdropCursor, { scale: 1.045 });
    const backdropX = gsap.quickTo(backdropCursor, "x", { duration: 1.5, ease: "power2.out" });
    const backdropY = gsap.quickTo(backdropCursor, "y", { duration: 1.5, ease: "power2.out" });
    const logoX = gsap.quickTo(logoCursor, "x", { duration: 1.3, ease: "power2.out" });
    const logoY = gsap.quickTo(logoCursor, "y", { duration: 1.3, ease: "power2.out" });

    const onMove = (event: globalThis.PointerEvent) => {
      const nx = event.clientX / window.innerWidth - 0.5;
      const ny = event.clientY / window.innerHeight - 0.5;
      backdropX(-nx * 24);
      backdropY(-ny * 14);
      logoX(nx * 14);
      logoY(ny * 8);
    };

    const onLeave = () => {
      backdropX(0);
      backdropY(0);
      logoX(0);
      logoY(0);
    };

    window.addEventListener("pointermove", onMove, { passive: true });
    document.addEventListener("pointerleave", onLeave);
    return () => {
      window.removeEventListener("pointermove", onMove);
      document.removeEventListener("pointerleave", onLeave);
    };
  }, { scope: hero });

  // Depth-push optical dissolve for the title logo.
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

    const outgoing = logos.filter(
      (logo) => logo !== incoming && Number(gsap.getProperty(logo, "opacity")) > 0.01,
    );

    if (Number(gsap.getProperty(incoming, "opacity")) <= 0.01) {
      gsap.set(incoming, { x: 0, y: 12, scale: 0.88, opacity: 0, filter: "blur(10px)" });
    }

    const timeline = gsap.timeline();
    if (outgoing.length) {
      timeline.to(outgoing, {
        opacity: 0,
        y: -10,
        scale: 1.12,
        filter: "blur(10px)",
        duration: sceneDuration * 0.68,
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
      duration: sceneDuration * 0.92,
      ease: motionEase,
      overwrite: "auto",
      clearProps: "filter",
    }, sceneDuration * 0.22);
  }, { scope: stage, dependencies: [activeIndex] });

  return (
    <section
      className={styles.hero}
      ref={hero}
      aria-label="Featured titles"
      aria-roledescription="carousel"
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setPaused(false);
      }}
      onPointerDown={handlePointerDown}
      onPointerUp={handlePointerUp}
      onPointerCancel={() => { swipeStart.current = null; }}
    >
      <div className={styles.backdropIntro}>
        <CinematicBackdrop titles={titles} activeIndex={activeIndex} onActiveReady={handleActiveReady} />
      </div>
      <div className={styles.shade} aria-hidden="true" />
      <div className={styles.stage} ref={stage} data-hero-stage>
        <div className={styles.logoIntro}>
          <div className={styles.titleGroup} data-logo-cursor>
            {titles.map((title, index) => {
              const isActive = index === activeIndex;
              const isNext = titles.length > 1 && index === (activeIndex + 1) % titles.length;
              return (
                <Link
                  key={title.id}
                  href={`/title/${title.id}`}
                  transitionTypes={[filmOpenTransition]}
                  className={styles.titleLink}
                  aria-label={`Details for ${title.title}`}
                  aria-hidden={!isActive}
                  tabIndex={isActive ? 0 : -1}
                  title="View details"
                  data-reveal-logo
                  data-active={isActive ? "true" : undefined}
                >
                  <TitleLogo title={title} className={styles.logo} priority={index === 0 || isActive || isNext} />
                </Link>
              );
            })}
          </div>
        </div>
        <div className={styles.pickerIntro} data-hero-picker>
          <FeaturedPicker
            titles={titles}
            activeIndex={activeIndex}
            onSelect={selectIndex}
            intervalMs={SLIDE_INTERVAL_MS}
            paused={autoplayPaused}
          />
        </div>
      </div>
      <a href="#browse" className={`${styles.scroll} ${styles.scrollIntro}`} data-hero-scroll aria-label="Explore more" title="Explore more">
        <ChevronDown size={21} strokeWidth={1.5} aria-hidden />
      </a>
    </section>
  );
}
