"use client";

import { useEffect, useRef } from "react";
import styles from "./segment-loader.module.css";

interface SegmentLoaderProps {
  size?: "sm" | "md" | "lg";
  label?: string;
  className?: string;
}

const COUNT = 8;
const SEGMENTS = [0, 1, 2, 3, 4, 5, 6, 7];
const ROUND_TRIP_MS = 860;

export function SegmentLoader({ size = "md", label = "Loading", className = "" }: SegmentLoaderProps) {
  const trackRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const track = trackRef.current;
    if (!track) return;

    const nodes = Array.from(track.children) as HTMLElement[];
    const reduced = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduced) {
      nodes.forEach((node, idx) => {
        node.dataset.lvl = idx === 3 || idx === 4 ? "2" : "0";
      });
      return;
    }

    let raf = 0;
    let lastKey = "";
    const start = performance.now();

    const frame = (now: number) => {
      const phase = ((now - start) % ROUND_TRIP_MS) / ROUND_TRIP_MS * Math.PI * 2;
      // Fast shuttle through the center with crisp turnarounds at both ends.
      const norm = 0.5 - 0.5 * Math.cos(phase);
      const head = Math.round(norm * (COUNT - 1));
      const dir = Math.sin(phase) >= 0 ? 1 : -1;
      const key = `${head}:${dir}`;

      if (key !== lastKey) {
        lastKey = key;
        for (let i = 0; i < COUNT; i++) {
          const trail = (head - i) * dir;
          if (trail === 0) nodes[i].dataset.lvl = "head";
          else if (trail === 1) nodes[i].dataset.lvl = "1";
          else if (trail === 2) nodes[i].dataset.lvl = "2";
          else if (trail === 3) nodes[i].dataset.lvl = "3";
          else nodes[i].dataset.lvl = "0";
        }
      }

      raf = window.requestAnimationFrame(frame);
    };

    raf = window.requestAnimationFrame(frame);
    return () => window.cancelAnimationFrame(raf);
  }, []);

  return (
    <div
      ref={trackRef}
      className={`${styles.loader} ${styles[size]} ${className}`}
      role="status"
      aria-label={label}
    >
      {SEGMENTS.map((idx) => (
        <span
          key={idx}
          className={styles.segment}
          data-lvl={idx === 0 ? "head" : "0"}
          aria-hidden="true"
        />
      ))}
    </div>
  );
}
