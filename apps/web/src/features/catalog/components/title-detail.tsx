import Link from "next/link";
import { Play } from "lucide-react";
import type { MediaTitle, TitleDetails } from "../types";
import { TitleScene } from "./title-scene";
import { TitleDetailsSections } from "./title-details-sections";
import { SeasonEpisodes } from "./season-episodes";
import styles from "./title-scene.module.css";

interface TitleDetailProps {
  title: MediaTitle;
  details?: TitleDetails;
  related: MediaTitle[];
}

export function TitleDetail({ title, details, related }: TitleDetailProps) {
  const trailer = details?.media.videos.find((v) => v.type === "Trailer") ?? details?.media.videos[0];
  const hasEpisodes = title.kind === "series" && Boolean(details?.seasonList && details.seasonList.length > 0);

  return (
    <>
      <TitleScene
        key={title.id}
        title={title}
        certification={details?.certification}
        related={related.slice(0, 6)}
        trailerKey={trailer?.site === "YouTube" ? trailer.key : undefined}
        afterHero={
          hasEpisodes && details?.seasonList ? (
            <SeasonEpisodes
              key={title.id}
              titleId={title.id}
              titleName={title.title}
              titleYear={title.year}
              seasons={details.seasonList}
            />
          ) : undefined
        }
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
