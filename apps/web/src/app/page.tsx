import { fetchAnime, fetchHomeFeed, fetchTitleDetail } from "@/features/catalog/api";
import { MediaShelf } from "@/features/catalog/components/media-shelf";
import { BecauseYouWatchedShelf } from "@/features/home/because-you-watched-shelf";
import { ContinueWatchingShelf } from "@/features/home/continue-watching-shelf";
import { FeaturedHero } from "@/features/home/featured-hero";
import { StreamingInIndia, type PlatformTile } from "@/features/home/streaming-in-india";
import { TabbedShelf, type TabbedShelfTab } from "@/features/home/tabbed-shelf";

const providerLabels: Record<string, string> = {
  "provider-netflix": "Netflix",
  "provider-prime": "Prime Video",
  "provider-apple": "Apple TV",
  "provider-hotstar": "JioHotstar",
  "provider-crunchyroll": "Crunchyroll",
  "provider-zee5": "Zee5",
  "provider-mubi": "MUBI",
  "provider-sonyliv": "Sony Liv",
  "provider-tubi": "Tubi TV",
  "provider-netflix-kids": "Netflix Kids",
  "provider-sunnxt": "Sun Nxt",
  "provider-hoichoi": "Hoichoi",
  "provider-aha": "aha",
  "provider-lionsgate": "Lionsgate Play",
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

  const recSeeds = [...home.hero, ...home.top].filter(
    (item, idx, arr) => arr.findIndex((other) => other.id === item.id) === idx,
  ).slice(0, 8);

  const initialSeedDetail = recSeeds[0] ? await fetchTitleDetail(recSeeds[0].id) : null;

  const providerLogoMap = new Map<string, string>();
  const providerOrder: string[] = [];
  for (const p of home.providers) {
    if (p.logo) providerLogoMap.set(p.id, p.logo);
    if (!providerOrder.includes(p.id)) providerOrder.push(p.id);
  }

  const providerShelfMap = new Map(
    home.feed.filter((shelf) => shelf.kind === "provider" && shelf.titles.length > 0).map((s) => [s.id, s]),
  );

  const platformTiles: PlatformTile[] = [];
  for (const id of providerOrder) {
    const shelf = providerShelfMap.get(id);
    if (!shelf) continue;
    platformTiles.push({
      id,
      name: providerLabels[id] ?? shelf.title.replace(/^On\s+/i, ""),
      logo: providerLogoMap.get(id),
      titles: shelf.titles,
    });
  }

  // Include any provider shelf that didn't appear in home.providers.
  for (const [id, shelf] of providerShelfMap) {
    if (!platformTiles.some((p) => p.id === id)) {
      platformTiles.push({
        id,
        name: providerLabels[id] ?? shelf.title.replace(/^On\s+/i, ""),
        logo: providerLogoMap.get(id),
        titles: shelf.titles,
      });
    }
  }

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
        <ContinueWatchingShelf />

        <StreamingInIndia platforms={platformTiles} />

        <BecauseYouWatchedShelf
          fallbackSeeds={recSeeds}
          initialRelated={initialSeedDetail?.related ?? []}
        />

        {home.top.length > 0 && (
          <MediaShelf id="top-10" heading="Top 10 today" titles={home.top} variant="ranked" />
        )}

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
