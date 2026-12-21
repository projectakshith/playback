import type { MediaTitle } from "../types";
import styles from "./title-meta.module.css";

export function TitleMeta({ title, showGenres = true }: { title: MediaTitle; showGenres?: boolean }) {
  return (
    <div className={styles.meta}>
      <span>{title.year}</span>
      {title.duration && <span>{title.duration}</span>}
      <span>{title.kind === "movie" ? "Movie" : "Series"}</span>
      {showGenres && <span className={styles.genres}>{title.genres.join(" / ")}</span>}
    </div>
  );
}
