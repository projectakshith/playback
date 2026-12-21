import { featuredTitles, getTitlesByKind } from "@/features/catalog/catalog";
import { MediaShelf } from "@/features/catalog/components/media-shelf";
import { FeaturedHero } from "@/features/home/featured-hero";

export default function HomePage() {
  return (
    <main>
      <FeaturedHero titles={featuredTitles} />
      <div id="browse" className="browse-shell">
        <MediaShelf heading="Discover TV shows" titles={getTitlesByKind("series")} href="/shows" />
        <MediaShelf heading="Explore movies" titles={getTitlesByKind("movie")} href="/movies" />
      </div>
    </main>
  );
}
