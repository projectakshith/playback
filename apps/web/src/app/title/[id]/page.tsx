import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { catalog, getTitle } from "@/features/catalog/catalog";
import { TitleDetail } from "@/features/catalog/components/title-detail";

interface TitlePageProps {
  params: Promise<{ id: string }>;
}

export function generateStaticParams() {
  return catalog.map(({ id }) => ({ id }));
}

export async function generateMetadata({ params }: TitlePageProps): Promise<Metadata> {
  const title = getTitle((await params).id);
  return { title: title ? `${title.title} | Playback` : "Title | Playback" };
}

export default async function TitlePage({ params }: TitlePageProps) {
  const title = getTitle((await params).id);
  if (!title) notFound();
  const related = catalog.filter((item) => item.id !== title.id).slice(0, 4);
  return <TitleDetail title={title} related={related} />;
}
