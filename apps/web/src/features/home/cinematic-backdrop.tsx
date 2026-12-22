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
    ...(title.transitionArtwork ? { "--transition-image": `url("${title.transitionArtwork}")` } : {}),
  } as CSSProperties;
}

export function CinematicBackdrop({ titles, activeIndex }: CinematicBackdropProps) {
  const root = useRef<HTMLDivElement>(null);
  const previousIndex = useRef<number | null>(null);
  const transition = useRef<gsap.core.Timeline | null>(null);
  const ambientTween = useRef<gsap.core.Tween | null>(null);
  const zCounter = useRef(1);

  // Steadicam depth-push transition paired with continuous Ken Burns camera drift.
  useGSAP(() => {
    if (!root.current) return;

    const layers = Array.from(root.current.querySelectorAll<HTMLElement>("[data-backdrop-layer]"));
    const images = Array.from(root.current.querySelectorAll<HTMLElement>("[data-backdrop-img]"));
    const opticalLayers = Array.from(root.current.querySelectorAll<HTMLElement>("[data-optical-layer]"));
    transition.current?.kill();
    ambientTween.current?.kill();

    const startAmbientDrift = (index: number, resetStart: boolean) => {
      if (prefersReducedMotion()) return;
      const activeImage = images[index];
      if (!activeImage) return;

      const startX = index % 2 === 0 ? -0.9 : 0.9;
      const endX = -startX * (1.1 / 0.9);
      if (resetStart) {
        gsap.set(activeImage, { scale: 1.035, xPercent: startX, yPercent: -0.5 });
      }

      ambientTween.current = gsap.to(activeImage, {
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
        if (!isActive && images[index]) {
          gsap.set(images[index], { scale: 1.035, xPercent: 0, yPercent: 0 });
        }
      });
      if (opticalLayers.length) gsap.set(opticalLayers, { autoAlpha: 0 });
      startAmbientDrift(activeIndex, true);
      return;
    }

    const incoming = layers[activeIndex];
    const incomingOptic = incoming.querySelector<HTMLElement>("[data-optical-layer]");
    const outgoing = layers.filter(
      (layer, index) => index !== activeIndex && Number(gsap.getProperty(layer, "opacity")) > 0.01,
    );
    const outgoingOptics = outgoing
      .map((layer) => layer.querySelector<HTMLElement>("[data-optical-layer]"))
      .filter((el): el is HTMLElement => el !== null);
    const incomingWasHidden = Number(gsap.getProperty(incoming, "opacity")) <= 0.01;

    zCounter.current += 1;
    gsap.set(incoming, { zIndex: zCounter.current });

    const duration = sceneDuration * 1.1;
    if (incomingWasHidden) {
      gsap.set(incoming, { autoAlpha: 0, xPercent: 0, yPercent: 2.2, scale: 1.09 });
      if (incomingOptic) gsap.set(incomingOptic, { autoAlpha: 0.95 });
    }

    // Never snap the outgoing visible image — leave it at its live Ken Burns coordinates
    // while it pushes past the camera, then quietly reset it once fully hidden.
    startAmbientDrift(activeIndex, incomingWasHidden);

    const timeline = gsap.timeline({
      onComplete: () => {
        layers.forEach((layer, index) => {
          if (index !== activeIndex) {
            gsap.set(layer, { autoAlpha: 0, xPercent: 0, yPercent: 0, scale: 1, zIndex: 0 });
            if (images[index]) {
              gsap.set(images[index], { scale: 1.035, xPercent: 0, yPercent: 0 });
            }
          } else {
            gsap.set(layer, { zIndex: 1 });
          }
        });
        if (opticalLayers.length) gsap.set(opticalLayers, { autoAlpha: 0 });
        zCounter.current = 1;
      },
    });

    // Incoming settles gently from depth while outgoing pushes softly past the camera.
    timeline
      .to(incoming, { yPercent: 0, scale: 1, duration, ease: motionEase }, 0)
      .to(incoming, { autoAlpha: 1, duration: duration * 0.92, ease: crossfadeEase }, 0.04);

    if (incomingOptic) {
      timeline.to(incomingOptic, { autoAlpha: 0, duration, ease: crossfadeEase }, 0.06);
    }

    if (outgoing.length) {
      timeline.to(outgoing, { scale: 1.16, yPercent: -1.6, duration, ease: motionEase }, 0);
      if (outgoingOptics.length) {
        timeline.to(outgoingOptics, { autoAlpha: 0.95, duration: duration * 0.82, ease: crossfadeEase }, 0);
      }
    }

    transition.current = timeline;
  }, { scope: root, dependencies: [activeIndex] });

  return (
    <div className={styles.backdrop} ref={root} aria-hidden="true">
      <div className={styles.parallax} data-backdrop-parallax>
        <div className={styles.cursor} data-backdrop-cursor>
          {titles.map((title, index) => (
            <div
              key={title.id}
              data-backdrop-layer
              data-active={index === activeIndex ? "true" : undefined}
              className={styles.layer}
              style={artworkStyle(title)}
            >
              <div className={styles.drift} data-backdrop-img>
                <Image
                  src={title.images?.heroOriginal ?? title.backdrop ?? title.artwork}
                  alt=""
                  fill
                  priority={index === 0}
                  loading={index === 0 ? undefined : "eager"}
                  unoptimized
                  sizes="100vw"
                />
                {title.transitionArtwork && <div className={styles.optical} data-optical-layer />}
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
