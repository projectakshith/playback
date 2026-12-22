import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { fetchTitleDetail } from "@/features/catalog/api";
import { PlayerView } from "@/features/player/player-view";

export const metadata: Metadata = { title: "Watch | Playback" };

export default async function WatchPage({ params }: { params: Promise<{ id: string }> }) {
  const detail = await fetchTitleDetail((await params).id);
  if (!detail) notFound();
  return <PlayerView title={detail.title} related={detail.related.slice(0, 4)} />;
}
