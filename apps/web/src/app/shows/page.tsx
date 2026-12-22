import type { Metadata } from "next";
import { fetchTitles } from "@/features/catalog/api";
import { CatalogView } from "@/features/catalog/components/catalog-view";

export const metadata: Metadata = { title: "TV Shows | Playback" };

export default async function ShowsPage() {
  return <CatalogView heading="TV Shows" titles={await fetchTitles("series")} />;
}
