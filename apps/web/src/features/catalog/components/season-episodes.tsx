"use client";

import { useEffect, useMemo, useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { Play, Star } from "lucide-react";
import { fetchSeasonEpisodes } from "../api";
import type { EpisodeSummary, SeasonSummary } from "../types";
import styles from "./season-episodes.module.css";

interface SeasonEpisodesProps {
  titleId: string;
  seasons: SeasonSummary[];
}

function formatAirDate(raw?: string) {
  if (!raw) return "";
  const parts = raw.split("-").map(Number);
  if (parts.length !== 3 || parts.some(Number.isNaN)) return raw;
  return new Date(parts[0], parts[1] - 1, parts[2]).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

export function SeasonEpisodes({ titleId, seasons }: SeasonEpisodesProps) {
  const validSeasons = useMemo(
    () => seasons.filter((season) => season.seasonNumber > 0),
    [seasons],
  );
  const [selected, setSelected] = useState<number>(() => validSeasons[0]?.seasonNumber ?? 1);
  const [reloadKey, setReloadKey] = useState(0);
  const [result, setResult] = useState<{ key: string; episodes: EpisodeSummary[] } | null>(null);
  const [errorKey, setErrorKey] = useState<string | null>(null);

  const requestKey = `${titleId}:${selected}:${reloadKey}`;
  const episodes = result?.key === requestKey ? result.episodes : null;
  const failed = errorKey === requestKey;

  useEffect(() => {
    if (!validSeasons.length) return;
    const controller = new AbortController();
    let mounted = true;
    fetchSeasonEpisodes(titleId, selected, controller.signal)
      .then((list) => {
        if (mounted) {
          setResult({ key: requestKey, episodes: list });
          setErrorKey(null);
        }
      })
      .catch(() => {
        if (mounted && !controller.signal.aborted) setErrorKey(requestKey);
      });
    return () => {
      mounted = false;
      controller.abort();
    };
  }, [titleId, selected, requestKey, reloadKey, validSeasons.length]);

  if (!validSeasons.length) return null;

  const activeSeason = validSeasons.find((season) => season.seasonNumber === selected);

  return (
    <section className={styles.section} aria-labelledby="season-episodes-title">
      <div className={styles.sectionHead}>
        <div>
          <h2 id="season-episodes-title">Seasons &amp; episodes</h2>
          <p>
            {activeSeason
              ? `${activeSeason.name} · ${activeSeason.episodeCount} episode${activeSeason.episodeCount === 1 ? "" : "s"}`
              : "Pick a season"}
          </p>
        </div>
      </div>

      <div className={styles.seasonTabs} role="tablist" aria-label="Seasons">
        {validSeasons.map((season) => {
          const active = season.seasonNumber === selected;
          return (
            <button
              key={season.seasonNumber}
              type="button"
              role="tab"
              aria-selected={active}
              className={`${styles.seasonTab} ${active ? styles.seasonTabActive : ""}`}
              onClick={() => setSelected(season.seasonNumber)}
            >
              <span>Season {season.seasonNumber}</span>
              <em>{season.episodeCount}</em>
            </button>
          );
        })}
      </div>

      {failed ? (
        <div className={styles.state}>
          <p>Episodes for this season could not be loaded.</p>
          <button
            type="button"
            className={styles.retryBtn}
            onClick={() => {
              setErrorKey(null);
              setReloadKey((value) => value + 1);
            }}
          >
            Try again
          </button>
        </div>
      ) : episodes === null ? (
        <div className={styles.episodeGrid} aria-label="Loading episodes">
          {Array.from({ length: 6 }).map((_, index) => (
            <div key={index} className={styles.skeletonCard}>
              <span className={styles.skeletonStill} />
              <span className={styles.skeletonLine} />
              <span className={`${styles.skeletonLine} ${styles.skeletonShort}`} />
            </div>
          ))}
        </div>
      ) : episodes.length === 0 ? (
        <p className={styles.state}>No episodes are listed for this season yet.</p>
      ) : (
        <div className={styles.episodeGrid}>
          {episodes.map((episode) => (
            <Link
              key={`${episode.seasonNumber}-${episode.episodeNumber}`}
              href={`/watch/${titleId}?season=${episode.seasonNumber}&episode=${episode.episodeNumber}`}
              className={styles.episodeCard}
            >
              <div className={styles.still}>
                {episode.still ? (
                  <Image
                    src={episode.still}
                    alt=""
                    fill
                    unoptimized
                    sizes="(max-width: 700px) 92vw, (max-width: 1100px) 46vw, 360px"
                  />
                ) : (
                  <span className={styles.stillFallback} aria-hidden>
                    E{String(episode.episodeNumber).padStart(2, "0")}
                  </span>
                )}
                <span className={styles.playOverlay} aria-hidden>
                  <Play size={18} fill="currentColor" />
                </span>
                {episode.runtimeMinutes ? (
                  <span className={styles.duration}>{episode.runtimeMinutes}m</span>
                ) : null}
              </div>
              <div className={styles.episodeMeta}>
                <div className={styles.episodeTitle}>
                  <span className={styles.episodeNumber}>
                    E{String(episode.episodeNumber).padStart(2, "0")}
                  </span>
                  <h3>{episode.name}</h3>
                </div>
                {episode.overview ? <p>{episode.overview}</p> : null}
                <div className={styles.episodeFoot}>
                  {episode.airDate ? <span>{formatAirDate(episode.airDate)}</span> : <span />}
                  {episode.voteAverage && episode.voteAverage > 0 ? (
                    <span className={styles.rating}>
                      <Star size={11} fill="currentColor" aria-hidden />
                      {episode.voteAverage.toFixed(1)}
                    </span>
                  ) : null}
                </div>
              </div>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}
