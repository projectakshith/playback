"use client";

import Image from "next/image";
import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { adaptTMDBImage, useSlowConnection } from "@/features/catalog/image-url";
import { crossfadeEase, gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { sceneDuration } from "@/components/motion/tokens";
import styles from "./cinematic-backdrop.module.css";

interface CinematicBackdropProps {
  titles: MediaTitle[];
  activeIndex: number;
  onActiveReady?: (index: number) => void;
}

function artworkStyle(title: MediaTitle): CSSProperties {
  return {
    "--desktop-position": title.artworkPosition ?? "center",
    "--mobile-position": title.artworkPosition ?? "center",
  } as CSSProperties;
}

export function CinematicBackdrop({ titles, activeIndex, onActiveReady }: CinematicBackdropProps) {
  const root = useRef<HTMLDivElement>(null);
  const previousIndex = useRef<number | null>(null);
  const transition = useRef<gsap.core.Timeline | null>(null);
  const ambientTween = useRef<gsap.core.Tween | null>(null);
  const zCounter = useRef(1);
  const [loadedIds, setLoadedIds] = useState<Record<string, boolean>>({});
  const [primedNext, setPrimedNext] = useState(false);
  const slowNet = useSlowConnection();

  const markLoaded = useCallback((id: string, index: number) => {
    setLoadedIds((prev) => (prev[id] ? prev : { ...prev, [id]: true }));
    if (index === 0) setPrimedNext(true);
    if (index === activeIndex) onActiveReady?.(index);
  }, [activeIndex, onActiveReady]);

  // Pause ambient Ken Burns drift whenever the hero is scrolled off-screen.
  useEffect(() => {
    const node = root.current;
    if (!node || typeof IntersectionObserver === "undefined") return;
    const observer = new IntersectionObserver(
      ([entry]) => {
        if (entry.isIntersecting) {
          ambientTween.current?.resume();
        } else {
          ambientTween.current?.pause();
        }
      },
      { threshold: 0.05 },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  // If slide 0 finishes from cache or takes too long, allow next-slide prefetch shortly after mount.
  useEffect(() => {
    const timer = window.setTimeout(() => setPrimedNext(true), 2200);
    return () => window.clearTimeout(timer);
  }, []);

  const nextIndex = titles.length > 1 ? (activeIndex + 1) % titles.length : -1;
  const activeTitle = titles[activeIndex];
  useEffect(() => {
    if (activeTitle && loadedIds[activeTitle.id]) {
      onActiveReady?.(activeIndex);
    }
  }, [activeIndex, activeTitle, loadedIds, onActiveReady]);

  // Steadicam depth-push transition paired with continuous Ken Burns camera drift.
  useGSAP(() => {
    if (!root.current) return;

    const layers = Array.from(root.current.querySelectorAll<HTMLElement>("[data-backdrop-layer]"));
    const drifts = Array.from(root.current.querySelectorAll<HTMLElement>("[data-backdrop-drift]"));
    transition.current?.kill();
    ambientTween.current?.kill();

    const startAmbientDrift = (index: number, resetStart: boolean) => {
      if (prefersReducedMotion()) return;
      const activeDrift = drifts[index];
      if (!activeDrift) return;

      const startX = index % 2 === 0 ? -0.9 : 0.9;
      const endX = -startX * (1.1 / 0.9);
      if (resetStart) {
        gsap.set(activeDrift, { scale: 1.035, xPercent: startX, yPercent: -0.5 });
      }

      ambientTween.current = gsap.to(activeDrift, {
        scale: 1.085,
        xPercent: endX,
        yPercent: 0.7,
        duration: 18,
        ease: "sine.inOut",
        repeat: -1,
        yoyo: true,
      });
    };

    const previous = previousIndex.current;
    previousIndex.current = activeIndex;

    if (previous === null || previous === activeIndex || prefersReducedMotion()) {
      layers.forEach((layer, index) => {
        const isActive = index === activeIndex;
        gsap.set(layer, {
          autoAlpha: isActive ? 1 : 0,
          xPercent: 0,
          yPercent: 0,
          scale: 1,
          zIndex: isActive ? 1 : 0,
        });
        if (!isActive && drifts[index]) {
          gsap.set(drifts[index], { scale: 1.035, xPercent: 0, yPercent: 0 });
        }
      });
      startAmbientDrift(activeIndex, true);
      return;
    }

    const incoming = layers[activeIndex];
    if (!incoming) return;

    const outgoing = layers.filter(
      (layer, index) => index !== activeIndex && Number(gsap.getProperty(layer, "opacity")) > 0.01,
    );
    const incomingWasHidden = Number(gsap.getProperty(incoming, "opacity")) <= 0.01;

    zCounter.current += 1;
    gsap.set(incoming, { zIndex: zCounter.current });

    const duration = sceneDuration * 1.1;
    if (incomingWasHidden) {
      gsap.set(incoming, { autoAlpha: 0, xPercent: 0, yPercent: 2.2, scale: 1.09 });
    }

    // Leave outgoing drift untouched while fading out, resetting only once fully hidden.
    startAmbientDrift(activeIndex, incomingWasHidden);

    const timeline = gsap.timeline({
      onComplete: () => {
        layers.forEach((layer, index) => {
          if (index !== activeIndex) {
            gsap.set(layer, { autoAlpha: 0, xPercent: 0, yPercent: 0, scale: 1, zIndex: 0 });
            if (drifts[index]) {
              gsap.set(drifts[index], { scale: 1.035, xPercent: 0, yPercent: 0 });
            }
          } else {
            gsap.set(layer, { zIndex: 1 });
          }
        });
        zCounter.current = 1;
      },
    });

    timeline
      .to(incoming, { yPercent: 0, scale: 1, duration, ease: motionEase }, 0)
      .to(incoming, { autoAlpha: 1, duration: duration * 0.92, ease: crossfadeEase }, 0.04);

    if (outgoing.length) {
      timeline.to(outgoing, { scale: 1.16, yPercent: -1.6, duration, ease: motionEase }, 0);
    }

    transition.current = timeline;
  }, { scope: root, dependencies: [activeIndex] });

  return (
    <div className={styles.backdrop} ref={root} aria-hidden="true">
      <div className={styles.parallax} data-backdrop-parallax>
        <div className={styles.cursor} data-backdrop-cursor>
          {titles.map((title, index) => {
            const isActive = index === activeIndex;
            const isNext = primedNext && index === nextIndex;
            const isLoaded = Boolean(loadedIds[title.id]);
            const rawHeroSrc = title.images?.heroOriginal || title.images?.hero || title.backdrop || title.artwork || "";
            const heroSrc = adaptTMDBImage(rawHeroSrc, "hero", slowNet);
            const shouldMount = Boolean(heroSrc) && (isActive || isNext || isLoaded);

            return (
              <div
                key={title.id}
                data-backdrop-layer
                data-active={isActive ? "true" : undefined}
                className={styles.layer}
                style={artworkStyle(title)}
              >
                <div className={styles.drift} data-backdrop-drift>
                  {shouldMount && (
                    <Image
                      src={heroSrc}
                      alt=""
                      fill
                      priority={index === 0}
                      loading={index === 0 ? "eager" : "lazy"}
                      fetchPriority={isActive ? "high" : "low"}
                      decoding="async"
                      unoptimized
                      sizes="100vw"
                      className={`${styles.heroImg} ${isLoaded ? styles.heroImgReady : styles.heroImgPending}`}
                      onLoad={() => markLoaded(title.id, index)}
                      ref={(el) => {
                        if (el?.complete && el.naturalWidth > 0 && !loadedIds[title.id]) {
                          window.requestAnimationFrame(() => markLoaded(title.id, index));
                        }
                      }}
                    />
                  )}
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}
