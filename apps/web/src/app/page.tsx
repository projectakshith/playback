import { fetchHomeFeed } from "@/features/catalog/api";
import { MediaShelf } from "@/features/catalog/components/media-shelf";
import { FeaturedHero } from "@/features/home/featured-hero";
import { ProviderStrip } from "@/features/home/provider-strip";

export default async function HomePage() {
  const home = await fetchHomeFeed();
  const shelfIds = new Set(home.feed.map((shelf) => shelf.id));

  return (
    <main>
      <FeaturedHero titles={home.hero} />
      <div id="browse" className="browse-shell">
        <ProviderStrip providers={home.providers} availableShelfIds={shelfIds} />
        {home.top.length > 0 && (
          <MediaShelf id="top-10" heading="Top 10 today" titles={home.top} variant="ranked" />
        )}
        {home.feed.map((shelf, index) => (
          <MediaShelf
            key={shelf.id}
            id={shelf.id}
            heading={shelf.title}
            titles={shelf.titles}
            href={shelf.href}
            variant={index % 2 === 0 ? "landscape" : "poster"}
          />
        ))}
      </div>
    </main>
  );
}
