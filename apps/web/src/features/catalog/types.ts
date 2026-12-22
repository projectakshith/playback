export type MediaKind = "movie" | "series";

export interface MediaImageSet {
  poster?: string;
  posterSmall?: string;
  posterTiny?: string;
  backdrop?: string;
  hero?: string;
  heroOriginal?: string;
  logo?: string;
  logoInline?: string;
  logoSmall?: string;
  providerLogo?: string;
  profile?: string;
  profileSmall?: string;
  episodeStill?: string;
}

export interface MediaTitle {
  id: string;
  tmdbId?: number;
  title: string;
  kind: MediaKind;
  year: number;
  releaseDate?: string;
  duration?: string;
  genres: string[];
  synopsis: string;
  artwork: string;
  backdrop?: string;
  transitionArtwork?: string;
  poster?: string;
  logo?: { src: string; width: number; height: number };
  artworkPosition?: string;
  voteAverage?: number;
  voteCount?: number;
  popularity?: number;
  score?: number;
  source?: string;
  images?: MediaImageSet;
}

export interface FeedShelf {
  id: string;
  title: string;
  kind?: string;
  href?: string;
  reason?: string;
  titles: MediaTitle[];
}

export interface ProviderSummary {
  id: string;
  name: string;
  logo?: string;
}

export interface HomeFeedResponse {
  seed: string;
  source: string;
  proxied: boolean;
  hero: MediaTitle[];
  continue: MediaTitle[];
  top: MediaTitle[];
  providers: ProviderSummary[];
  feed: FeedShelf[];
}

export interface FeedPageResponse {
  seed: string;
  source: string;
  cursor: number;
  nextCursor?: number | null;
  shelves: FeedShelf[];
}

export interface TitleDetailResponse {
  title: MediaTitle;
  related: MediaTitle[];
  source: string;
}
