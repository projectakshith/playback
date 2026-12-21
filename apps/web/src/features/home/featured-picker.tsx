import Image from "next/image";
import Link from "next/link";
import { ChevronLeft, ChevronRight, ArrowUpRight } from "lucide-react";
import { useEffect, useRef } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import styles from "./featured-picker.module.css";

interface FeaturedPickerProps {
  titles: MediaTitle[];
  activeIndex: number;
  onSelect: (index: number) => void;
}

export function FeaturedPicker({ titles, activeIndex, onSelect }: FeaturedPickerProps) {
  const railRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const rail = railRef.current;
    const selected = rail?.children.item(activeIndex);
    if (!rail || !selected || rail.scrollWidth <= rail.clientWidth) return;

    const railBounds = rail.getBoundingClientRect();
    const selectedBounds = selected.getBoundingClientRect();
    if (selectedBounds.left >= railBounds.left && selectedBounds.right <= railBounds.right) return;

    rail.scrollTo({
      left: rail.scrollLeft + selectedBounds.left - railBounds.left - (rail.clientWidth - selectedBounds.width) / 2,
      behavior: window.matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth",
    });
  }, [activeIndex]);
  function move(direction: number) {
    onSelect((activeIndex + direction + titles.length) % titles.length);
  }

  return (
    <div className={styles.picker}>
      <div className={styles.heading}>
        <h2>In the spotlight</h2>
        <span className={styles.rule} aria-hidden="true" />
        <Link href="/movies" className={styles.all}>All movies <ArrowUpRight size={14} aria-hidden /></Link>
        <div className={styles.arrows}>
          <button type="button" onClick={() => move(-1)} aria-label="Previous featured title"><ChevronLeft size={20} strokeWidth={1.6} aria-hidden /></button>
          <button type="button" onClick={() => move(1)} aria-label="Next featured title"><ChevronRight size={20} strokeWidth={1.6} aria-hidden /></button>
        </div>
      </div>
      <div className={styles.posters} ref={railRef} aria-label="Select featured title">
        {titles.map((title, index) => (
          <button
            key={title.id}
            type="button"
            className={styles.poster}
            aria-pressed={index === activeIndex}
            aria-label={`Show ${title.title}`}
            onClick={() => onSelect(index)}
          >
            <div className={styles.artwork}>
              <Image src={title.poster ?? title.artwork} alt="" fill unoptimized sizes="(max-width: 700px) 33vw, 12vw" />
            </div>
            <span className={styles.name}>{title.title}</span>
            <span className={styles.indicator} aria-hidden="true" />
          </button>
        ))}
      </div>
    </div>
  );
}
