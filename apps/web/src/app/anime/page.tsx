import type { Metadata } from "next";
import { fetchAnime } from "@/features/catalog/api";
import { CatalogView } from "@/features/catalog/components/catalog-view";

export const metadata: Metadata = { title: "Anime | Playback" };

export default async function AnimePage() {
  return <CatalogView heading="Anime" titles={await fetchAnime()} />;
}
