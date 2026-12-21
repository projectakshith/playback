import type { Metadata } from "next";
import { getTitlesByKind } from "@/features/catalog/catalog";
import { CatalogView } from "@/features/catalog/components/catalog-view";

export const metadata: Metadata = { title: "Movies | Playback" };

export default function MoviesPage() {
  return <CatalogView heading="Movies" titles={getTitlesByKind("movie")} />;
}
