"use client";

import Image from "next/image";
import { useRef, type CSSProperties } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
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
  const previous = useRef<number | null>(null);
  const transition = useRef<gsap.core.Timeline | null>(null);

  useGSAP(() => {
    const container = root.current;
    if (!container) return;

    const layers = Array.from(container.querySelectorAll<HTMLElement>("[data-backdrop-layer]"));
    const incoming = layers[activeIndex];
    const optical = container.querySelector<HTMLElement>("[data-optical-layer]");
    const lastIndex = previous.current;
    previous.current = activeIndex;
    transition.current?.kill();

    if (!incoming || !optical) return;

    if (prefersReducedMotion()) {
      gsap.set([...layers, optical], { clearProps: "opacity,visibility,zIndex,transform,willChange" });
      return;
    }

    if (lastIndex === null || lastIndex === activeIndex) {
      gsap.set(layers, { autoAlpha: 0, zIndex: 0, clearProps: "transform,willChange" });
      gsap.set(incoming, { autoAlpha: 1, zIndex: 2 });
      gsap.set(optical, { autoAlpha: 0, clearProps: "transform,willChange" });
      return;
    }

    const outgoing = layers.filter((layer) => layer !== incoming && Number(gsap.getProperty(layer, "opacity")) > 0);
    const hidden = layers.filter((layer) => layer !== incoming && !outgoing.includes(layer));
    gsap.set(hidden, { autoAlpha: 0, zIndex: 0, clearProps: "transform,willChange" });
    gsap.set(outgoing, { zIndex: 1, willChange: "opacity" });

    if (Number(gsap.getProperty(incoming, "opacity")) < 0.01) {
      gsap.set(incoming, { opacity: 0, scale: 1.025 });
    }

    gsap.set(incoming, { zIndex: 2, visibility: "visible", willChange: "opacity,transform" });
    gsap.set(optical, { autoAlpha: 0, scale: 1.025, willChange: "opacity,transform" });

    const timeline = gsap.timeline({
      defaults: { ease: motionEase },
      onComplete: () => {
        gsap.set(outgoing, { autoAlpha: 0, zIndex: 0, clearProps: "transform,willChange" });
        gsap.set(incoming, { autoAlpha: 1, clearProps: "transform,willChange" });
        gsap.set(optical, { autoAlpha: 0, clearProps: "transform,willChange" });
      },
    });
    transition.current = timeline;

    // The optical texture contains the blur and chromatic shift already.
    // Only opacity and transform change at runtime.
    timeline
      .to(optical, { autoAlpha: 0.9, duration: 0.19 }, 0)
      .to(incoming, { autoAlpha: 1, scale: 1, duration: 0.74 }, 0.1)
      .to(outgoing, { autoAlpha: 0, duration: 0.55 }, 0.18)
      .to(optical, { autoAlpha: 0, scale: 1, duration: 0.58 }, 0.21);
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
        </div>
      ))}
      <div className={styles.optical} data-optical-layer style={artworkStyle(titles[activeIndex])} />
    </div>
  );
}
