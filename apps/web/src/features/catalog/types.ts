export type MediaKind = "movie" | "series";

export interface MediaTitle {
  id: string;
  title: string;
  kind: MediaKind;
  year: number;
  duration?: string;
  genres: string[];
  synopsis: string;
  artwork: string;
  backdrop?: string;
  transitionArtwork?: string;
  poster?: string;
  logo?: { src: string; width: number; height: number };
  artworkPosition?: string;
}
