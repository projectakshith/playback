import type { Metadata } from "next";
import { fetchTitles } from "@/features/catalog/api";
import { CatalogView } from "@/features/catalog/components/catalog-view";

export const metadata: Metadata = { title: "Search | Playback" };

export default async function SearchPage() {
  return <CatalogView heading="Search" titles={await fetchTitles()} search />;
}
