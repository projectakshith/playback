import Link from "next/link";
import { ArrowUpRight } from "lucide-react";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import styles from "./media-shelf.module.css";

interface MediaShelfProps {
  heading: string;
  titles: MediaTitle[];
  href?: string;
}

export function MediaShelf({ heading, titles, href }: MediaShelfProps) {
  return (
    <section className={styles.shelf} aria-label={heading}>
      <div className={styles.heading}>
        <h2>{heading}</h2>
        {href && <Link href={href} className={styles.link}>View all <ArrowUpRight size={15} aria-hidden /></Link>}
      </div>
      <div className={styles.items} data-pair={titles.length === 2 ? "true" : undefined}>
        {titles.map((title) => <MediaCard key={title.id} title={title} />)}
      </div>
    </section>
  );
}
