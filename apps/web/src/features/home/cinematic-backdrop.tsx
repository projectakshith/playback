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

    const direction = activeIndex > previous ? 1 : -1;
    const incoming = layers[activeIndex];
    const incomingOptic = opticalLayers[activeIndex];
    const outgoing = layers.filter((layer, index) => index !== activeIndex && Number(gsap.getProperty(layer, "opacity")) > 0);
    const outgoingOptics = opticalLayers.filter((_, index) => outgoing.includes(layers[index]));
    const travel = 7;
    const overscan = 1.15;

    // An invisible incoming image starts off-center. If a transition is interrupted,
    // retain every visible layer's current position and blend.
    if (Number(gsap.getProperty(incoming, "opacity")) === 0) {
      gsap.set(incoming, { xPercent: direction * travel, scale: overscan });
      gsap.set(incomingOptic, { autoAlpha: 0.86 });
    }

    // Scale provides enough image beyond each edge to cover the horizontal travel.
    // The shared opacity curve keeps the combined artwork fully opaque throughout.
    const timeline = gsap.timeline({
      defaults: { ease: motionEase, duration: sceneDuration },
      onComplete: () => {
        gsap.set(layers, { clearProps: "transform" });
        gsap.set(opticalLayers, { autoAlpha: 0 });
      },
    });
    timeline
      .to(layers, { autoAlpha: targetOpacity }, 0)
      .to(incoming, { xPercent: 0, scale: 1 }, 0)
      .to(incomingOptic, { autoAlpha: 0 }, 0);

    if (outgoing.length) {
      timeline
        .to(outgoing, { xPercent: -direction * travel, scale: overscan }, 0)
        .to(outgoingOptics, { autoAlpha: 0.86 }, 0);
    }
    transition.current = timeline;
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
