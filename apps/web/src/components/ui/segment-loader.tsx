import styles from "./segment-loader.module.css";

interface SegmentLoaderProps {
  size?: "sm" | "md" | "lg";
  label?: string;
  className?: string;
}

const SEGMENTS = [0, 1, 2, 3, 4, 5, 6, 7];

export function SegmentLoader({ size = "md", label = "Loading", className = "" }: SegmentLoaderProps) {
  return (
    <div
      className={`${styles.loader} ${styles[size]} ${className}`}
      role="status"
      aria-label={label}
    >
      {SEGMENTS.map((idx) => (
        <span
          key={idx}
          className={styles.segment}
          style={{ animationDelay: `${idx * 0.1}s` }}
          aria-hidden="true"
        />
      ))}
    </div>
  );
}
