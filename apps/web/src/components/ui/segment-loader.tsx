import styles from "./segment-loader.module.css";

export type SegmentLoaderVariant = "bolt" | "whip" | "dual" | "pulse" | "charge";

interface SegmentLoaderProps {
  size?: "sm" | "md" | "lg";
  variant?: SegmentLoaderVariant;
  label?: string;
  className?: string;
}

const SEGMENTS = [0, 1, 2, 3, 4, 5, 6, 7];

export function SegmentLoader({
  size = "md",
  variant = "bolt",
  label = "Loading",
  className = "",
}: SegmentLoaderProps) {
  return (
    <div
      className={`${styles.loader} ${styles[size]} ${className}`}
      role="status"
      aria-label={label}
    >
      {SEGMENTS.map((idx) => (
        <span
          key={idx}
          className={`${styles.segment} ${styles[`${variant}${idx}`]}`}
          aria-hidden="true"
        />
      ))}
    </div>
  );
}
