import type { ReactNode } from "react";
import Image from "next/image";
import Link from "next/link";
import { ArrowLeft } from "lucide-react";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import { TitleLogo } from "./title-logo";
import { TitleMeta } from "./title-meta";
import { WatchlistButton } from "@/features/watchlist/watchlist-button";
import styles from "./title-scene.module.css";

interface TitleSceneProps {
  title: MediaTitle;
  related: MediaTitle[];
  backHref: string;
  backLabel: string;
  playControl: ReactNode;
  playLabel: string;
  status?: string;
}

export function TitleScene({ title, related, backHref, backLabel, playControl, playLabel, status }: TitleSceneProps) {
  return (
    <main className={styles.scene}>
      <div className={styles.backdrop}>
        <Image
          src={title.artwork}
          alt=""
          fill
          priority
          unoptimized
          sizes="100vw"
          style={{ objectPosition: title.artworkPosition }}
        />
      </div>
      <div className={styles.shade} aria-hidden="true" />
      <div className={styles.inner}>
        <div className={styles.top}>
          <Link href={backHref} className={styles.back}>
            <ArrowLeft size={17} strokeWidth={1.8} aria-hidden />
            <span>{backLabel}</span>
          </Link>
        </div>
        <div className={styles.controls}>
          <div className={styles.playArea}>
            {playControl}
            <span className={styles.playLabel}>{playLabel}</span>
            {status && <span className={styles.status}>{status}</span>}
          </div>
          <div className={styles.watchlist}>
            <WatchlistButton titleId={title.id} />
          </div>
        </div>
        <div className={styles.lower}>
          <div className={styles.content}>
            <p className={styles.genres}>{title.genres.join(" / ")}</p>
            <TitleLogo title={title} className={styles.logo} />
            <TitleMeta title={title} showGenres={false} />
            <p className={styles.synopsis}>{title.synopsis}</p>
          </div>
          <section className={styles.related} aria-label="More to explore">
            <div className={styles.relatedHeading}>
              <h2>More to explore</h2>
              <span aria-hidden="true" />
            </div>
            <div className={styles.cards}>
              {related.map((item) => <MediaCard key={item.id} title={item} variant="poster" />)}
            </div>
          </section>
        </div>
      </div>
    </main>
  );
}
