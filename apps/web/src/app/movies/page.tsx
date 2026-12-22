import type { Metadata } from "next";
import { fetchTitles } from "@/features/catalog/api";
import { CatalogView } from "@/features/catalog/components/catalog-view";

export const metadata: Metadata = { title: "Movies | Playback" };

export default async function MoviesPage() {
  return <CatalogView heading="Movies" titles={await fetchTitles("movie")} />;
}
