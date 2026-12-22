"use client";

import Image from "next/image";
import { useRef, type CSSProperties } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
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

  useGSAP(() => {
    if (!root.current) return;

    const layers = Array.from(root.current.querySelectorAll<HTMLElement>("[data-backdrop-layer]"));
    const opticalLayers = Array.from(root.current.querySelectorAll<HTMLElement>("[data-optical-layer]"));
    const targetOpacity = (index: number) => index === activeIndex ? 1 : 0;
    transition.current?.kill();
    const previous = previousIndex.current;
    previousIndex.current = activeIndex;

    if (previous === null || previous === activeIndex || prefersReducedMotion()) {
      gsap.set(layers, { autoAlpha: targetOpacity, clearProps: "transform" });
      gsap.set(opticalLayers, { autoAlpha: 0 });
      return;
    }

    // Build the defocus first, dissolve while both scenes are soft, and then
    // restore detail. The inexpensive texture contains the blur and RGB shift.
    const participating = layers.filter((layer, index) => index === activeIndex || Number(gsap.getProperty(layer, "opacity")) > 0);
    const visibleOptics = opticalLayers.filter((_, index) => participating.includes(layers[index]));
    const focusPeak = sceneDuration * 0.44;
    const refocusStart = sceneDuration * 0.49;

    // The overlapping scene weights sum to one, including on interrupted transitions.
    transition.current = gsap.timeline({ defaults: { ease: motionEase } })
      .to(visibleOptics, { autoAlpha: 1, duration: focusPeak }, 0)
      .to(participating, { scale: 1.045, duration: focusPeak }, 0)
      .to(layers, { autoAlpha: targetOpacity, duration: sceneDuration * 0.65 }, sceneDuration * 0.17)
      .to(opticalLayers, { autoAlpha: 0, duration: sceneDuration - refocusStart }, refocusStart)
      .to(layers, { scale: 1, duration: sceneDuration - refocusStart, clearProps: "transform" }, refocusStart);
  }, { scope: root, dependencies: [activeIndex] });

  return (
    <div className={styles.backdrop} ref={root} aria-hidden="true">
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
  );
}
