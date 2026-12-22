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
      playControl={
        <Link href={`/watch/${title.id}`} className={styles.playButton}>
          <Play size={16} strokeWidth={2} fill="currentColor" aria-hidden />
          <span>Watch now</span>
        </Link>
      }
    />
  );
}
