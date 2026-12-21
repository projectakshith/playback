import { featuredTitles, getTitlesByKind } from "@/features/catalog/catalog";
import { MediaShelf } from "@/features/catalog/components/media-shelf";
import { FeaturedHero } from "@/features/home/featured-hero";

export default function HomePage() {
  return (
    <main className="page-shell">
        <FeaturedHero titles={featuredTitles} />
        <MediaShelf heading="Explore movies" titles={getTitlesByKind("movie")} href="/movies" />
        <MediaShelf heading="TV shows" titles={getTitlesByKind("series")} href="/shows" />
    </main>
  );
}
