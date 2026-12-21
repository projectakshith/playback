import type { Metadata } from "next";
import { getTitlesByKind } from "@/features/catalog/catalog";
import { CatalogView } from "@/features/catalog/components/catalog-view";

export const metadata: Metadata = { title: "TV Shows | Playback" };

export default function ShowsPage() {
  return <CatalogView heading="TV Shows" titles={getTitlesByKind("series")} />;
}
