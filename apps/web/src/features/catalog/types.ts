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
  artworkPosition?: string;
}
