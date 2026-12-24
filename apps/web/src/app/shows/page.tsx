import type { Metadata } from "next";
import { fetchHub, fetchTitles } from "@/features/catalog/api";
import { CatalogView } from "@/features/catalog/components/catalog-view";
import { HubView } from "@/features/catalog/components/hub-view";

export const metadata: Metadata = { title: "TV Shows | Playback" };

export default async function ShowsPage() {
  const hub = await fetchHub("shows");
  if (hub && hub.shelves.length > 0) {
    return <HubView section="shows" label="TV Shows" initialHub={hub} />;
  }
  return <CatalogView heading="TV Shows" titles={await fetchTitles("series")} />;
}
