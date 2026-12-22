"use client";

import { useRef, useState } from "react";
import Image from "next/image";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { useScrollFade } from "@/components/motion/use-scroll-fade";
import type { MediaTitle } from "@/features/catalog/types";
import { MediaCard } from "@/features/catalog/components/media-card";
import styles from "./tabbed-shelf.module.css";

export interface TabbedShelfTab {
  id: string;
  label: string;
  logo?: string;
  titles: MediaTitle[];
}

interface TabbedShelfProps {
  id: string;
  heading: string;
  tabs: TabbedShelfTab[];
  variant?: "landscape" | "poster";
}

export function TabbedShelf({ id, heading, tabs, variant = "poster" }: TabbedShelfProps) {
  const [activeId, setActiveId] = useState(tabs[0]?.id ?? "");
  const sectionRef = useRef<HTMLElement>(null);
  const trackRef = useRef<HTMLDivElement>(null);
  const { maskStyle } = useScrollFade(trackRef, activeId);

  useGSAP(() => {
    if (!sectionRef.current || prefersReducedMotion()) return;

    const header = sectionRef.current.querySelector("[data-tabbed-head]");
    const cards = Array.from(trackRef.current?.children ?? []).slice(0, 8);
    const tl = gsap.timeline({
      scrollTrigger: {
        trigger: sectionRef.current,
        start: "top 92%",
        once: true,
      },
    });
    if (header) {
      tl.fromTo(
        header,
        { opacity: 0, y: 14, filter: "blur(6px)" },
        { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.78, ease: motionEase, clearProps: "opacity,transform,filter" },
        0,
      );
    }
    if (cards.length) {
      tl.fromTo(
        cards,
        { opacity: 0, y: 20, filter: "blur(8px)" },
        { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.88, stagger: 0.05, ease: motionEase, clearProps: "opacity,transform,filter" },
        0.1,
      );
    }
  }, { scope: sectionRef });

  if (!tabs.length) return null;

  const activeTab = tabs.find((tab) => tab.id === activeId) ?? tabs[0];

  return (
    <section id={id} ref={sectionRef} className={styles.section} aria-label={heading}>
      <div className={styles.header} data-tabbed-head>
        <div className={styles.titleRow}>
          <h2>{heading}</h2>
          <span className={styles.rule} aria-hidden="true" />
        </div>
        <div className={styles.tabs} role="tablist" aria-label={heading} data-lenis-prevent-horizontal>
          {tabs.map((tab) => {
            const active = tab.id === activeTab.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={active}
                className={styles.tab}
                onClick={() => setActiveId(tab.id)}
              >
                {tab.logo && (
                  <Image src={tab.logo} alt="" width={22} height={22} unoptimized />
                )}
                <span>{tab.label}</span>
              </button>
            );
          })}
        </div>
      </div>

      <div
        key={activeTab.id}
        ref={trackRef}
        className={`${styles.track} ${variant === "landscape" ? styles.landscape : styles.poster}`}
        style={maskStyle}
        data-lenis-prevent-horizontal
      >
        {activeTab.titles.map((title) => (
          <MediaCard key={title.id} title={title} variant={variant} />
        ))}
      </div>
    </section>
  );
}
