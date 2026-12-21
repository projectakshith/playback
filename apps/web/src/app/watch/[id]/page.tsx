import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { catalog, getRelatedTitles, getTitle } from "@/features/catalog/catalog";
import { PlayerView } from "@/features/player/player-view";

export const metadata: Metadata = { title: "Watch | Playback" };

export function generateStaticParams() {
  return catalog.map(({ id }) => ({ id }));
}

export default async function WatchPage({ params }: { params: Promise<{ id: string }> }) {
  const title = getTitle((await params).id);
  if (!title) notFound();
  return <PlayerView title={title} related={getRelatedTitles(title.id)} />;
}
