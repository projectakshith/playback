import type { EpisodeSummary, SeasonSummary } from "@/features/catalog/types";

export interface NextEpisode { season: number; episode: number; name: string }
export function availableEpisode(episode: EpisodeSummary) {
  return !episode.airDate || episode.airDate <= new Date().toISOString().slice(0, 10);
}
export function nextInSeason(episodes: EpisodeSummary[], season: number, episode: number): NextEpisode | null {
  const next = episodes.filter((item) => item.episodeNumber > episode && availableEpisode(item)).sort((a,b) => a.episodeNumber-b.episodeNumber)[0];
  return next ? { season, episode: next.episodeNumber, name: next.name } : null;
}
export function followingSeason(seasons: SeasonSummary[], season: number): number | null {
  return seasons.filter((item) => item.seasonNumber > season && item.episodeCount > 0).sort((a,b) => a.seasonNumber-b.seasonNumber)[0]?.seasonNumber ?? null;
}
