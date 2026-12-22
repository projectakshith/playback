import type { Metadata } from "next";
import { SportsView } from "@/features/sports/sports-view";

export const metadata: Metadata = { title: "Sports | Playback" };

export default function SportsPage() {
  return <SportsView />;
}
