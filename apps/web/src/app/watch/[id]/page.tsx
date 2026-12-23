import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { fetchSeasonEpisodes, fetchTitleDetail } from "@/features/catalog/api";
import { followingSeason, nextInSeason, type NextEpisode } from "@/features/player/next-episode";
import { PlayerView } from "@/features/player/player-view";

export const metadata: Metadata = { title: "Watch | Playback" };

interface WatchPageProps {
  params: Promise<{ id: string }>;
  searchParams: Promise<{ season?: string; episode?: string }>;
}

function parsePositive(value: string | undefined, fallback: number): number {
  const parsed = Number.parseInt(value ?? "", 10);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : fallback;
}

export default async function WatchPage({ params, searchParams }: WatchPageProps) {
  const [{ id }, query] = await Promise.all([params, searchParams]);
  const detail = await fetchTitleDetail(id);
  if (!detail) notFound();
  const season = parsePositive(query.season, 1);
  const episode = parsePositive(query.episode, 1);
  let nextEpisode: NextEpisode | null = null;
  let runtimeMinutes = detail.details?.runtimeMinutes ?? 0;
  if (detail.title.kind === "series" && !id.startsWith("anime-")) {
    const episodes = await fetchSeasonEpisodes(id, season, AbortSignal.timeout(4000)).catch(() => []);
    runtimeMinutes = episodes.find((item) => item.episodeNumber === episode)?.runtimeMinutes ?? runtimeMinutes;
    nextEpisode = nextInSeason(episodes, season, episode);
    if (!nextEpisode && episodes.some((item) => item.episodeNumber === episode) && episode >= Math.max(...episodes.map((item) => item.episodeNumber))) {
      const nextSeason = followingSeason(detail.details?.seasonList ?? [], season);
      if (nextSeason !== null) {
        const following = await fetchSeasonEpisodes(id, nextSeason, AbortSignal.timeout(4000)).catch(() => []);
        nextEpisode = nextInSeason(following, nextSeason, 0);
      }
    }
  }
  return (
    <PlayerView
      title={detail.title}
      related={detail.related.slice(0, 4)}
      season={season}
      episode={episode}
      runtimeMinutes={runtimeMinutes}
      nextEpisode={nextEpisode}
    />
  );
}
