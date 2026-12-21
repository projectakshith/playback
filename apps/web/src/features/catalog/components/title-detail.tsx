import Image from "next/image";
import Link from "next/link";
import { ArrowLeft, Play } from "lucide-react";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import { TitleLogo } from "./title-logo";
import { TitleMeta } from "./title-meta";
import { WatchlistButton } from "@/features/watchlist/watchlist-button";
import action from "@/components/ui/action.module.css";
import styles from "./title-detail.module.css";

export function TitleDetail({ title, related }: { title: MediaTitle; related: MediaTitle[] }) {
  return (
    <main className={styles.page}>
      <section className={styles.hero}>
        <div className={styles.image}>
          <Image
            src={title.backdrop ?? title.artwork}
            alt=""
            fill
            priority
            unoptimized
            sizes="100vw"
            style={{ objectPosition: title.artworkPosition }}
          />
        </div>
        <div className={styles.shade} aria-hidden="true" />
        <div className={styles.wrapper}>
          <Link className={styles.back} href={title.kind === "movie" ? "/movies" : "/shows"}><ArrowLeft size={17} aria-hidden /> Browse</Link>
          <div className={styles.body}>
            <TitleLogo title={title} className={styles.logo} />
            <div className={styles.content}>
              <p className={styles.genres}>{title.genres.join(" / ")}</p>
              <div className={styles.metadata}><TitleMeta title={title} showGenres={false} /></div>
              <p className={styles.synopsis}>{title.synopsis}</p>
              <div className={styles.actions}>
                <Link href={`/watch/${title.id}`} className={`${action.button} ${action.primary}`}><Play size={17} fill="currentColor" aria-hidden /> Watch now</Link>
                <WatchlistButton titleId={title.id} />
              </div>
            </div>
            <section className={styles.related} aria-label="More to explore">
              <div className={styles.relatedHeading}><h2>More to explore</h2><span /></div>
              <div className={styles.cards}>
                {related.map((item) => <MediaCard key={item.id} title={item} variant="poster" />)}
              </div>
            </section>
          </div>
        </div>
      </section>
    </main>
  );
}
