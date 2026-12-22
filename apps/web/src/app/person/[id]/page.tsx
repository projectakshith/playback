import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { fetchPersonDetail } from "@/features/catalog/api";
import { PersonView } from "@/features/person/person-view";

interface PersonPageProps {
  params: Promise<{ id: string }>;
}

export async function generateMetadata({ params }: PersonPageProps): Promise<Metadata> {
  const person = await fetchPersonDetail((await params).id);
  return { title: person ? `${person.name} | Playback` : "Person | Playback" };
}

export default async function PersonPage({ params }: PersonPageProps) {
  const person = await fetchPersonDetail((await params).id);
  if (!person) notFound();
  return <PersonView person={person} />;
}
