import Link from "next/link";
import { Play } from "lucide-react";
import type { MediaTitle } from "../types";
import { TitleScene } from "./title-scene";
import styles from "./title-scene.module.css";

export function TitleDetail({ title, related }: { title: MediaTitle; related: MediaTitle[] }) {
  return (
    <TitleScene
      title={title}
      related={related}
      backHref={title.kind === "movie" ? "/movies" : "/shows"}
      backLabel="Browse"
      playLabel="Watch now"
      playControl={
        <Link href={`/watch/${title.id}`} className={styles.playButton} aria-label="Watch now">
          <Play size={29} strokeWidth={1.5} fill="currentColor" aria-hidden />
        </Link>
      }
    />
  );
}
