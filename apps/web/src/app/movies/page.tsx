import type { Metadata } from "next";
import { fetchHub, fetchTitles } from "@/features/catalog/api";
import { CatalogView } from "@/features/catalog/components/catalog-view";
import { HubView } from "@/features/catalog/components/hub-view";

export const metadata: Metadata = { title: "Movies | Playback" };

export default async function MoviesPage() {
  const hub = await fetchHub("movies");
  if (hub && hub.shelves.length > 0) {
    return <HubView section="movies" label="Movies" initialHub={hub} />;
  }
  return <CatalogView heading="Movies" titles={await fetchTitles("movie")} />;
}
