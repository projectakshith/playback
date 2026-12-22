import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { fetchTitleDetail } from "@/features/catalog/api";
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
  return (
    <PlayerView
      title={detail.title}
      related={detail.related.slice(0, 4)}
      season={season}
      episode={episode}
      runtimeMinutes={detail.details?.runtimeMinutes ?? 0}
    />
  );
}
