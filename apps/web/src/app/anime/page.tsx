import type { Metadata } from "next";
import { fetchAnime, fetchHub } from "@/features/catalog/api";
import { CatalogView } from "@/features/catalog/components/catalog-view";
import { HubView } from "@/features/catalog/components/hub-view";

export const metadata: Metadata = { title: "Anime | Playback" };

export default async function AnimePage() {
  const hub = await fetchHub("anime");
  if (hub && hub.shelves.length > 0) {
    return <HubView section="anime" label="Anime" initialHub={hub} />;
  }
  return <CatalogView heading="Anime" titles={await fetchAnime()} />;
}
