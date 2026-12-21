import type { Metadata } from "next";
import { catalog } from "@/features/catalog/catalog";
import { CatalogView } from "@/features/catalog/components/catalog-view";

export const metadata: Metadata = { title: "Search | Playback" };

export default function SearchPage() {
  return <CatalogView heading="Search" titles={catalog} search />;
}
