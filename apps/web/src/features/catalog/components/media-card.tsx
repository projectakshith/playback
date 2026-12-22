"use client";

import { useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { ArrowUpRight, Film, Star } from "lucide-react";
import { adaptTMDBImage, useSlowConnection } from "../image-url";
import type { MediaTitle } from "../types";
import styles from "./media-card.module.css";

interface MediaCardProps {
  title: MediaTitle;
  variant?: "landscape" | "poster";
  rank?: number;
}

export function MediaCard({ title, variant = "landscape", rank }: MediaCardProps) {
  const slowNet = useSlowConnection();
  const posterSrc = title.images?.poster || title.poster || "";
  const backdropSrc = title.images?.backdrop || title.artwork || "";
  const rawImageSrc = variant === "poster" ? (posterSrc || backdropSrc) : (backdropSrc || posterSrc);
  const imageSrc = adaptTMDBImage(rawImageSrc, variant === "poster" ? "poster" : "backdrop", slowNet);
  const isPoster = variant === "poster" && Boolean(posterSrc);
  const rating = title.voteAverage && title.voteAverage > 0 ? title.voteAverage.toFixed(1) : null;
  const [loadedSrc, setLoadedSrc] = useState<string | null>(null);
  const isLoaded = !imageSrc || loadedSrc === imageSrc;

  const cardBody = (
    <Link href={`/title/${title.id}`} className={styles.card}>
      <div className={`${styles.artwork} ${variant === "poster" ? styles.poster : ""} ${imageSrc && !isLoaded ? styles.artworkLoading : styles.artworkReady}`}>
        {imageSrc ? (
          <Image
            src={imageSrc}
            alt=""
            fill
            unoptimized
            loading="lazy"
            decoding="async"
            sizes={variant === "poster" ? "(max-width: 600px) 44vw, 240px" : "(max-width: 600px) 78vw, 380px"}
            style={{ objectPosition: isPoster ? "center" : title.artworkPosition }}
            className={`${styles.img} ${isLoaded ? styles.imgReady : styles.imgPending}`}
            onLoad={() => setLoadedSrc(imageSrc)}
            ref={(el) => {
              if (el?.complete && el.naturalWidth > 0 && !isLoaded) {
                window.requestAnimationFrame(() => setLoadedSrc(imageSrc));
              }
            }}
          />
        ) : (
          <div className={styles.missingArtwork} aria-hidden="true">
            <Film size={20} strokeWidth={1.5} />
            <span>{title.title}</span>
          </div>
        )}
        {rating && (
          <span className={styles.rating} aria-label={`Rated ${rating} out of 10`}>
            <Star size={10} fill="currentColor" strokeWidth={0} aria-hidden />
            {rating}
          </span>
        )}
        <span className={styles.arrow}><ArrowUpRight size={17} strokeWidth={1.8} aria-hidden /></span>
      </div>
      <div className={styles.info}>
        <h3>{title.title}</h3>
        <span>
          {title.year > 0 ? title.year : "Upcoming"}
          {title.genres[0] && (
            <>
              <span className={styles.dot}>·</span>
              {title.genres[0]}
            </>
          )}
        </span>
      </div>
    </Link>
  );

  if (rank !== undefined) {
    return (
      <div className={styles.ranked}>
        <span
          className={`${styles.rankNumber} ${rank >= 10 ? styles.rankDouble : ""}`}
          aria-hidden="true"
        >
          {rank}
        </span>
        {cardBody}
      </div>
    );
  }

  return cardBody;
}
