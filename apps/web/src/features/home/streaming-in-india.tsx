"use client";

import { useRef, useState } from "react";
import Image from "next/image";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { useScrollFade } from "@/components/motion/use-scroll-fade";
import { MediaCard } from "@/features/catalog/components/media-card";
import type { MediaTitle } from "@/features/catalog/types";
import styles from "./streaming-in-india.module.css";

export interface PlatformTile {
  id: string;
  name: string;
  logo?: string;
  titles: MediaTitle[];
}

interface StreamingInIndiaProps {
  heading?: string;
  platforms: PlatformTile[];
}

export function StreamingInIndia({ heading = "Streaming in India", platforms }: StreamingInIndiaProps) {
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const sectionRef = useRef<HTMLElement>(null);
  const railRef = useRef<HTMLDivElement>(null);
  const { canLeft, canRight, maskStyle } = useScrollFade(railRef, String(platforms.length));

  useGSAP(() => {
    if (!sectionRef.current || !railRef.current || prefersReducedMotion()) return;
    const head = sectionRef.current.querySelector("[data-platform-head]");
    const tiles = Array.from(railRef.current.children).slice(0, 12);
    const labels = Array.from(railRef.current.querySelectorAll("[data-platform-label]")).slice(0, 12);
    const tl = gsap.timeline({
      scrollTrigger: { trigger: sectionRef.current, start: "top 92%", once: true },
    });
    if (head) {
      tl.fromTo(head, { opacity: 0, y: 12 }, { opacity: 1, y: 0, duration: 0.7, ease: motionEase, clearProps: "opacity,transform" }, 0);
    }
    if (tiles.length) {
      tl.fromTo(tiles, { opacity: 0, y: 16, scale: 0.94 }, { opacity: 1, y: 0, scale: 1, duration: 0.72, stagger: 0.032, ease: motionEase, clearProps: "opacity,transform" }, 0.06);
    }
    if (labels.length) {
      tl.fromTo(labels, { opacity: 0 }, { opacity: 1, duration: 0.62, stagger: 0.032, ease: motionEase, clearProps: "opacity" }, 0.16);
    }
  }, { scope: sectionRef });

  if (!platforms.length) return null;

  const activePlatform = selectedId ? platforms.find((p) => p.id === selectedId) : null;

  const scrollRail = (dir: number) => {
    if (!railRef.current) return;
    railRef.current.scrollBy({ left: dir * Math.max(320, railRef.current.clientWidth * 0.7), behavior: "smooth" });
  };

  return (
    <section id="streaming-platforms" ref={sectionRef} className={styles.section} aria-label={heading}>
      <div className={styles.header} data-platform-head>
        <h2>{heading}</h2>
        <div className={styles.arrows}>
          <button
            type="button"
            className={styles.arrowBtn}
            aria-label={`Scroll ${heading} left`}
            disabled={!canLeft}
            onClick={() => scrollRail(-1)}
          >
            <ChevronLeft size={16} strokeWidth={2} aria-hidden />
          </button>
          <button
            type="button"
            className={styles.arrowBtn}
            aria-label={`Scroll ${heading} right`}
            disabled={!canRight}
            onClick={() => scrollRail(1)}
          >
            <ChevronRight size={16} strokeWidth={2} aria-hidden />
          </button>
        </div>
      </div>

      <div className={styles.rail} ref={railRef} style={maskStyle} data-lenis-prevent-horizontal>
        {platforms.map((platform) => {
          const isActive = platform.id === selectedId;
          return (
            <button
              key={platform.id}
              type="button"
              className={`${styles.tile} ${isActive ? styles.tileActive : ""}`}
              aria-pressed={isActive}
              onClick={() => setSelectedId((curr) => (curr === platform.id ? null : platform.id))}
            >
              <span className={styles.iconBox}>
                {platform.logo ? (
                  <Image src={platform.logo} alt="" fill unoptimized sizes="124px" />
                ) : (
                  <span className={styles.fallbackLogo}>{platform.name.slice(0, 2)}</span>
                )}
              </span>
              <span className={styles.label} data-platform-label>{platform.name}</span>
            </button>
          );
        })}
      </div>

      {activePlatform && activePlatform.titles.length > 0 && (
        <div key={activePlatform.id} className={styles.drawer}>
          <div className={styles.drawerHead}>
            <h3>On <span>{activePlatform.name}</span></h3>
            <button type="button" className={styles.closeDrawer} onClick={() => setSelectedId(null)}>
              Close
            </button>
          </div>
          <div className={styles.titleRow} data-lenis-prevent-horizontal>
            {activePlatform.titles.map((title) => (
              <MediaCard key={title.id} title={title} variant="landscape" />
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
