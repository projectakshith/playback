import Image from "next/image";
import Link from "next/link";
import { ArrowLeft, Play } from "lucide-react";
import type { MediaTitle } from "../types";
import { MediaShelf } from "./media-shelf";
import { TitleMeta } from "./title-meta";
import { WatchlistButton } from "@/features/watchlist/watchlist-button";
import action from "@/components/ui/action.module.css";
import styles from "./title-detail.module.css";

export function TitleDetail({ title, related }: { title: MediaTitle; related: MediaTitle[] }) {
  return (
    <main className="page-shell">
      <section className={styles.hero}>
        <div className={styles.image}>
          <Image src={title.artwork} alt="" fill priority unoptimized sizes="100vw" style={{ objectPosition: title.artworkPosition }} />
        </div>
        <Link className={styles.back} href={title.kind === "movie" ? "/movies" : "/shows"}><ArrowLeft size={17} aria-hidden /> Browse</Link>
        <div className={styles.content}>
          <h1>{title.title}</h1>
          <TitleMeta title={title} />
          <p>{title.synopsis}</p>
          <div className={styles.actions}>
            <Link href={`/watch/${title.id}`} className={`${action.button} ${action.primary}`}><Play size={17} fill="currentColor" aria-hidden /> Watch now</Link>
            <WatchlistButton titleId={title.id} />
          </div>
        </div>
      </section>
      <MediaShelf heading="More to explore" titles={related} />
    </main>
  );
}
