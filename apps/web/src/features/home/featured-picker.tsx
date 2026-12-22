"use client";

import { useRef, type CSSProperties } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import styles from "./featured-picker.module.css";

interface FeaturedPickerProps {
  titles: MediaTitle[];
  activeIndex: number;
  onSelect: (index: number) => void;
  intervalMs?: number;
  paused?: boolean;
}

const BUTTON_STEP = 32; // 30px width + 2px gap

export function FeaturedPicker({
  titles,
  activeIndex,
  onSelect,
  intervalMs = 7000,
  paused = false,
}: FeaturedPickerProps) {
  const picker = useRef<HTMLDivElement>(null);
  const thumb = useRef<HTMLSpanElement>(null);
  const previousIndex = useRef<number | null>(null);
  const tween = useRef<gsap.core.Timeline | null>(null);

  useGSAP(() => {
    if (!thumb.current) return;
    tween.current?.kill();

    const targetX = activeIndex * BUTTON_STEP;
    const previous = previousIndex.current;
    previousIndex.current = activeIndex;

    if (previous === null || previous === activeIndex || prefersReducedMotion()) {
      gsap.set(thumb.current, { x: targetX, scaleX: 1 });
      return;
    }

    // Serene, unhurried glide across the dot track.
    tween.current = gsap.timeline()
      .to(thumb.current, { x: targetX, duration: 0.85, ease: motionEase }, 0);
  }, { scope: picker, dependencies: [activeIndex] });

  return (
    <div className={styles.picker} ref={picker} role="group" aria-label="Select featured title">
      <span className={styles.thumb} ref={thumb} aria-hidden="true">
        <span
          key={activeIndex}
          className={`${styles.thumbFill} ${paused ? styles.thumbPaused : ""}`}
          style={{ "--slide-duration": `${intervalMs}ms` } as CSSProperties}
        />
      </span>
      {titles.map((title, index) => (
        <button
          key={title.id}
          type="button"
          className={styles.indicator}
          aria-pressed={index === activeIndex}
          aria-label={`Show ${title.title}`}
          title={title.title}
          onClick={() => onSelect(index)}
        />
      ))}
    </div>
  );
}
