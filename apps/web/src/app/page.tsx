import { fetchHomeFeed } from "@/features/catalog/api";
import { MediaShelf } from "@/features/catalog/components/media-shelf";
import { FeaturedHero } from "@/features/home/featured-hero";

export default async function HomePage() {
  const home = await fetchHomeFeed();

  return (
    <main>
      <FeaturedHero titles={home.hero} />
      <div id="browse" className="browse-shell">
        {home.top.length > 0 && (
          <MediaShelf heading="Top 10 today" titles={home.top} variant="ranked" />
        )}
        {home.feed.map((shelf, index) => (
          <MediaShelf
            key={shelf.id}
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
