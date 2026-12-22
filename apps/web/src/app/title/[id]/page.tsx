import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { catalog } from "@/features/catalog/catalog";
import { fetchTitleDetail } from "@/features/catalog/api";
import { TitleDetail } from "@/features/catalog/components/title-detail";

interface TitlePageProps {
  params: Promise<{ id: string }>;
}

export function generateStaticParams() {
  return catalog.map(({ id }) => ({ id }));
}

export async function generateMetadata({ params }: TitlePageProps): Promise<Metadata> {
  const detail = await fetchTitleDetail((await params).id);
  return { title: detail ? `${detail.title.title} | Playback` : "Title | Playback" };
}

export default async function TitlePage({ params }: TitlePageProps) {
  const detail = await fetchTitleDetail((await params).id);
  if (!detail) notFound();
  return <TitleDetail title={detail.title} details={detail.details} related={detail.related} />;
}
