import { fetchAnime, fetchHomeFeed } from "@/features/catalog/api";
import { MediaShelf } from "@/features/catalog/components/media-shelf";
import { FeaturedHero } from "@/features/home/featured-hero";
import { TabbedShelf, type TabbedShelfTab } from "@/features/home/tabbed-shelf";

const providerLabels: Record<string, string> = {
  "provider-netflix": "Netflix",
  "provider-prime": "Prime Video",
  "provider-apple": "Apple TV+",
  "provider-hotstar": "JioHotstar",
  "provider-zee5": "ZEE5",
  "provider-sonyliv": "Sony LIV",
};

const indiaLabels: Record<string, string> = {
  "popular-in-india": "Popular in India",
  "hindi-cinema": "Hindi",
  "tamil-cinema": "Tamil",
  "telugu-cinema": "Telugu",
  "malayalam-cinema": "Malayalam",
  "kannada-cinema": "Kannada",
  "bengali-cinema": "Bengali",
  "marathi-cinema": "Marathi",
  "punjabi-cinema": "Punjabi",
};

export default async function HomePage() {
  const [home, anime] = await Promise.all([fetchHomeFeed(), fetchAnime()]);

  const providerLogoMap = new Map<string, string>();
  for (const p of home.providers) {
    if (p.logo) providerLogoMap.set(p.id, p.logo);
  }

  const platformTabs: TabbedShelfTab[] = home.feed
    .filter((shelf) => shelf.kind === "provider" && shelf.titles.length > 0)
    .map((shelf) => ({
      id: shelf.id,
      label: providerLabels[shelf.id] ?? shelf.title,
      logo: providerLogoMap.get(shelf.id),
      titles: shelf.titles,
    }));

  const indiaTabs: TabbedShelfTab[] = home.feed
    .filter((shelf) => (shelf.kind === "region" || shelf.kind === "language") && shelf.titles.length > 0)
    .map((shelf) => ({
      id: shelf.id,
      label: indiaLabels[shelf.id] ?? shelf.title,
      titles: shelf.titles,
    }));

  const coreShelves = home.feed.filter(
    (shelf) => shelf.kind !== "provider" && shelf.kind !== "region" && shelf.kind !== "language",
  );

  return (
    <main>
      <FeaturedHero titles={home.hero} />
      <div id="browse" className="browse-shell">
        {home.top.length > 0 && (
          <MediaShelf id="top-10" heading="Top 10 today" titles={home.top} variant="ranked" />
        )}

        <TabbedShelf
          id="streaming-platforms"
          heading="Streaming platforms"
          tabs={platformTabs}
          variant="landscape"
        />

        <TabbedShelf
          id="india"
          heading="From India"
          tabs={indiaTabs}
          variant="poster"
        />

        {anime.length > 0 && (
          <MediaShelf
            id="anime"
            heading="Anime"
            titles={anime.slice(0, 14)}
            href="/anime"
            variant="poster"
          />
        )}

        {coreShelves.map((shelf, index) => (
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
