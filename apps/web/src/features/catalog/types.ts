export type MediaKind = "movie" | "series";

export interface MediaTitle {
  id: string;
  title: string;
  displayTitle?: string;
  subtitle?: string;
  kind: MediaKind;
  year: number;
  duration?: string;
  genres: string[];
  synopsis: string;
  artwork: string;
  backdrop?: string;
  poster?: string;
  logo?: { src: string; width: number; height: number };
  artworkPosition?: string;
}
