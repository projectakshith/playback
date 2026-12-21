import Image from "next/image";
import Link from "next/link";
import { ArrowUpRight } from "lucide-react";
import type { MediaTitle } from "../types";
import styles from "./media-card.module.css";

interface MediaCardProps {
  title: MediaTitle;
  variant?: "landscape" | "poster";
}

export function MediaCard({ title, variant = "landscape" }: MediaCardProps) {
  const showPoster = variant === "poster" && title.poster;

  return (
    <Link href={`/title/${title.id}`} className={styles.card}>
      <div className={`${styles.artwork} ${variant === "poster" ? styles.poster : ""}`}>
        <Image
          src={showPoster || title.artwork}
          alt=""
          fill
          unoptimized
          sizes="(max-width: 600px) 45vw, (max-width: 1000px) 33vw, 25vw"
          style={{ objectPosition: showPoster ? "center" : title.artworkPosition }}
        />
        {variant === "landscape" && <h3 className={styles.imageLabel}>{title.title}</h3>}
        <span className={styles.arrow}><ArrowUpRight size={19} strokeWidth={1.7} aria-hidden /></span>
      </div>
      <div className={styles.info}>
        {variant === "poster" && <h3>{title.title}</h3>}
        <span>{title.year}<span className={styles.dot}>·</span>{title.genres[0]}</span>
      </div>
    </Link>
  );
}
