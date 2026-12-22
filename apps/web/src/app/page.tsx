import { fetchHomeFeed } from "@/features/catalog/api";
import { MediaShelf } from "@/features/catalog/components/media-shelf";
import { FeaturedHero } from "@/features/home/featured-hero";

export default async function HomePage() {
  const home = await fetchHomeFeed();

  return (
    <main>
      <FeaturedHero titles={home.hero} />
      <div id="browse" className="browse-shell">
        {home.feed.map((shelf) => (
          <MediaShelf
            key={shelf.id}
            heading={shelf.title}
            titles={shelf.titles}
            href={shelf.href}
          />
        ))}
      </div>
    </main>
  );
}
