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

export interface CastMember {
  id: number;
  name: string;
  character?: string;
  profile?: string;
  order: number;
}

export interface CrewMember {
  id: number;
  name: string;
  job: string;
  profile?: string;
}

export interface VideoItem {
  id: string;
  name: string;
  site: string;
  key: string;
  type: string;
  official: boolean;
}

export interface MediaGallery {
  videos: VideoItem[];
  backdrops: string[];
  posters: string[];
}

export interface WatchProvider {
  id: number;
  name: string;
  logo?: string;
}

export interface ExternalLinks {
  homepage?: string;
  imdbId?: string;
  instagram?: string;
  twitter?: string;
  wikidataId?: string;
}

export interface SeasonSummary {
  seasonNumber: number;
  name: string;
  episodeCount: number;
  airDate?: string;
  poster?: string;
  overview?: string;
}

export interface EpisodeSummary {
  episodeNumber: number;
  seasonNumber: number;
  name: string;
  overview?: string;
  still?: string;
  airDate?: string;
  runtimeMinutes?: number;
  voteAverage?: number;
}

export interface TitleDetails {
  tagline?: string;
  status?: string;
  certification?: string;
  originalLanguage?: string;
  budget?: number;
  revenue?: number;
  runtimeMinutes?: number;
  seasons?: number;
  episodes?: number;
  seasonList?: SeasonSummary[];
  studios?: string[];
  keywords?: string[];
  crew?: CrewMember[];
  cast?: CastMember[];
  media: MediaGallery;
  providers?: WatchProvider[];
  links?: ExternalLinks;
}

export interface PersonCredit {
  id: string;
  tmdbId: number;
  kind: string;
  title: string;
  character?: string;
  department?: string;
  job?: string;
  year?: number;
  releaseDate?: string;
  episodeCount?: number;
  poster?: string;
  popularity?: number;
  voteCount?: number;
}

export interface PersonDetail {
  id: number;
  name: string;
  biography?: string;
  knownForDepartment?: string;
  birthday?: string;
  deathday?: string;
  placeOfBirth?: string;
  profile?: string;
  creditCount: number;
  knownFor: PersonCredit[];
  credits: PersonCredit[];
  links?: ExternalLinks;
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
  details?: TitleDetails;
  related: MediaTitle[];
  source: string;
}

export interface HubResponse {
  section: "movies" | "shows" | "anime";
  genre?: string;
  source: string;
  genres: string[];
  hero: MediaTitle[];
  shelves: FeedShelf[];
}
