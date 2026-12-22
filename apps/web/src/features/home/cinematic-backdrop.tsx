"use client";

import Image from "next/image";
import { useRef, type CSSProperties } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { crossfadeEase, gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { sceneDuration } from "@/components/motion/tokens";
import styles from "./cinematic-backdrop.module.css";

interface CinematicBackdropProps {
  titles: MediaTitle[];
  activeIndex: number;
}

function artworkStyle(title: MediaTitle): CSSProperties {
  return {
    "--desktop-position": title.artworkPosition ?? "center",
    "--mobile-position": title.id === "spider-man-brand-new-day" ? "77% center" : title.artworkPosition ?? "center",
    "--transition-image": `url("${title.transitionArtwork ?? title.backdrop ?? title.artwork}")`,
  } as CSSProperties;
}

export function CinematicBackdrop({ titles, activeIndex }: CinematicBackdropProps) {
  const root = useRef<HTMLDivElement>(null);
  const previousIndex = useRef<number | null>(null);
  const transition = useRef<gsap.core.Timeline | null>(null);
  const zCounter = useRef(1);

  useGSAP(() => {
    if (!root.current) return;

    const layers = Array.from(root.current.querySelectorAll<HTMLElement>("[data-backdrop-layer]"));
    const opticalLayers = Array.from(root.current.querySelectorAll<HTMLElement>("[data-optical-layer]"));
    transition.current?.kill();

    const previous = previousIndex.current;
    previousIndex.current = activeIndex;

    if (previous === null || previous === activeIndex || prefersReducedMotion()) {
      layers.forEach((layer, index) => {
        const isActive = index === activeIndex;
        gsap.set(layer, {
          autoAlpha: isActive ? 1 : 0,
          xPercent: 0,
          scale: 1,
          zIndex: isActive ? 1 : 0,
        });
      });
      gsap.set(opticalLayers, { autoAlpha: 0 });
      return;
    }

    const direction = activeIndex > previous ? 1 : -1;
    const incoming = layers[activeIndex];
    const incomingOptic = opticalLayers[activeIndex];
    const outgoing = layers.filter(
      (layer, index) => index !== activeIndex && Number(gsap.getProperty(layer, "opacity")) > 0.01,
    );
    const outgoingOptics = opticalLayers.filter((_, index) => outgoing.includes(layers[index]));

    zCounter.current += 1;
    gsap.set(incoming, { zIndex: zCounter.current });

    // Start hidden incoming frames offset and soft-focused; 1.11 scale keeps full edge bleed.
    if (Number(gsap.getProperty(incoming, "opacity")) <= 0.01) {
      gsap.set(incoming, { xPercent: direction * 4.5, scale: 1.11, autoAlpha: 0 });
      gsap.set(incomingOptic, { autoAlpha: 0.9 });
    }

    const timeline = gsap.timeline({
      onComplete: () => {
        layers.forEach((layer, index) => {
          if (index !== activeIndex) {
            gsap.set(layer, { autoAlpha: 0, xPercent: 0, scale: 1, zIndex: 0 });
          } else {
            gsap.set(layer, { zIndex: 1 });
          }
        });
        gsap.set(opticalLayers, { autoAlpha: 0 });
        zCounter.current = 1;
      },
    });

    // Outgoing stays opaque underneath so incoming 0 -> 1 gives an exact brightness-neutral blend.
    timeline
      .to(incoming, { xPercent: 0, scale: 1, duration: sceneDuration, ease: motionEase }, 0)
      .to(incoming, { autoAlpha: 1, duration: sceneDuration, ease: crossfadeEase }, 0)
      .to(incomingOptic, { autoAlpha: 0, duration: sceneDuration, ease: crossfadeEase }, 0);

    if (outgoing.length) {
      timeline
        .to(outgoing, {
          xPercent: -direction * 4.5,
          scale: 1.11,
          duration: sceneDuration,
          ease: motionEase,
        }, 0)
        .to(outgoingOptics, {
          autoAlpha: 0.9,
          duration: sceneDuration,
          ease: crossfadeEase,
        }, 0);
    }

    transition.current = timeline;
  }, { scope: root, dependencies: [activeIndex] });

  return (
    <div className={styles.backdrop} ref={root} aria-hidden="true">
      <div className={styles.parallax} data-backdrop-parallax>
        {titles.map((title, index) => (
          <div
            key={title.id}
            data-backdrop-layer
            data-active={index === activeIndex ? "true" : undefined}
            className={styles.layer}
            style={artworkStyle(title)}
          >
            <Image
              src={title.backdrop ?? title.artwork}
              alt=""
              fill
              priority={index === 0}
              loading={index === 0 ? undefined : "eager"}
              unoptimized
              sizes="100vw"
            />
            <div className={styles.optical} data-optical-layer />
          </div>
        ))}
      </div>
    </div>
  );
}
