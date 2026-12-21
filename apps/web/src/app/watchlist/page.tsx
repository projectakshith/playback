import type { Metadata } from "next";
import { WatchlistView } from "@/features/watchlist/watchlist-view";

export const metadata: Metadata = { title: "My list | Playback" };

export default function WatchlistPage() {
  return <WatchlistView />;
}
