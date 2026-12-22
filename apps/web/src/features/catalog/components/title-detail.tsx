import Link from "next/link";
import { Play } from "lucide-react";
import type { MediaTitle, TitleDetails } from "../types";
import { TitleScene } from "./title-scene";
import { TitleDetailsSections } from "./title-details-sections";
import styles from "./title-scene.module.css";

interface TitleDetailProps {
  title: MediaTitle;
  details?: TitleDetails;
  related: MediaTitle[];
}

export function TitleDetail({ title, details, related }: TitleDetailProps) {
  const trailer = details?.media.videos.find((v) => v.type === "Trailer") ?? details?.media.videos[0];

  return (
    <>
      <TitleScene
        key={title.id}
        title={title}
        related={related.slice(0, 4)}
        trailerKey={trailer?.site === "YouTube" ? trailer.key : undefined}
        backHref={title.kind === "movie" ? "/movies" : "/shows"}
        backLabel="Browse"
        playControl={
          <Link href={`/watch/${title.id}`} className={styles.playButton}>
            <Play size={16} strokeWidth={2} fill="currentColor" aria-hidden />
            <span>Watch now</span>
          </Link>
        }
      />
      {details && <TitleDetailsSections title={title} details={details} />}
    </>
  );
}
