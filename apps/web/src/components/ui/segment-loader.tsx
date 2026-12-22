import type { CSSProperties } from "react";
import styles from "./segment-loader.module.css";

interface SegmentLoaderProps {
  size?: "sm" | "md" | "lg";
  label?: string;
  className?: string;
}

const SEGMENTS = [0, 1, 2, 3, 4, 5, 6, 7];
const STEP_S = 0.048;
const CYCLE_S = 14 * STEP_S;

export function SegmentLoader({ size = "md", label = "Loading", className = "" }: SegmentLoaderProps) {
  return (
    <div
      className={`${styles.loader} ${styles[size]} ${className}`}
      role="status"
      aria-label={label}
    >
      {SEGMENTS.map((idx) => {
        const fwdDelay = idx * STEP_S - CYCLE_S;
        const revDelay = (14 - idx) * STEP_S - CYCLE_S;
        const isEdge = idx === 0 || idx === SEGMENTS.length - 1;
        return (
          <span
            key={idx}
            className={`${styles.segment} ${isEdge ? styles.edge : ""}`}
            style={{
              "--fwd": `${fwdDelay.toFixed(3)}s`,
              "--rev": `${revDelay.toFixed(3)}s`,
              "--cycle": `${CYCLE_S.toFixed(3)}s`,
            } as CSSProperties}
            aria-hidden="true"
          />
        );
      })}
    </div>
  );
}
