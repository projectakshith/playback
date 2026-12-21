import Image from "next/image";
import Link from "next/link";
import { ArrowUpRight } from "lucide-react";
import type { MediaTitle } from "../types";
import styles from "./media-card.module.css";

export function MediaCard({ title }: { title: MediaTitle }) {
  return (
    <Link href={`/title/${title.id}`} className={styles.card}>
      <div className={styles.artwork}>
        <Image
          src={title.artwork}
          alt=""
          fill
          unoptimized
          sizes="(max-width: 600px) 74vw, (max-width: 1000px) 33vw, 25vw"
          style={{ objectPosition: title.artworkPosition }}
        />
        <span className={styles.arrow}><ArrowUpRight size={19} strokeWidth={2} aria-hidden /></span>
      </div>
      <div className={styles.info}>
        <h3>{title.title}</h3>
        <span>{title.year}<span className={styles.dot}>·</span>{title.genres[0]}</span>
      </div>
    </Link>
  );
}
