import type { MediaKind, MediaTitle } from "./types";

export const catalog: MediaTitle[] = [
  {
    id: "dune-part-two",
    title: "Dune: Part Two",
    kind: "movie",
    year: 2024,
    duration: "2h 46m",
    genres: ["Sci-fi", "Adventure"],
    synopsis: "Paul Atreides unites with Chani and the Fremen, facing a choice between love and the fate of an entire universe.",
    artwork: "/artwork/dune.jpg",
    transitionArtwork: "/artwork/dune-transition.jpg",
    poster: "/artwork/dune-poster.jpg",
    logo: { src: "/artwork/dune-logo.png", width: 1200, height: 361 },
    artworkPosition: "50% 62%",
  },
  {
    id: "spider-man-brand-new-day",
    title: "Spider-Man: Brand New Day",
    kind: "movie",
    year: 2026,
    genres: ["Action", "Adventure"],
    synopsis: "Peter Parker starts a new chapter in New York City as Spider-Man, carrying the weight of a life the world has forgotten.",
    artwork: "/artwork/spider-man.jpg",
    transitionArtwork: "/artwork/spider-man-backdrop-transition.jpg",
    poster: "/artwork/spider-man-poster.jpg",
    logo: { src: "/artwork/spider-man-logo.png", width: 1200, height: 372 },
    backdrop: "/artwork/spider-man-backdrop.jpg",
    artworkPosition: "54% 50%",
  },
  {
    id: "the-batman",
    title: "The Batman",
    kind: "movie",
    year: 2022,
    duration: "2h 56m",
    genres: ["Crime", "Thriller"],
    synopsis: "A young Batman investigates a series of murders that reveal a deeper corruption in the heart of Gotham City.",
    artwork: "/artwork/batman.jpg",
    transitionArtwork: "/artwork/batman-transition.jpg",
    poster: "/artwork/batman-poster.jpg",
    logo: { src: "/artwork/batman-logo.png", width: 1200, height: 490 },
  },
  {
    id: "interstellar",
    title: "Interstellar",
    kind: "movie",
    year: 2014,
    duration: "2h 49m",
    genres: ["Sci-fi", "Adventure"],
    synopsis: "With Earth becoming uninhabitable, a former pilot joins a mission through a wormhole in search of a future for humanity.",
    artwork: "/artwork/interstellar.jpg",
    transitionArtwork: "/artwork/interstellar-transition.jpg",
    poster: "/artwork/interstellar-poster.jpg",
    logo: { src: "/artwork/interstellar-logo.png", width: 1200, height: 340 },
  },
  {
    id: "severance",
    title: "Severance",
    kind: "series",
    year: 2022,
    genres: ["Thriller", "Sci-fi"],
    synopsis: "Employees at a mysterious company undergo a procedure that separates their work memories from their lives outside the office.",
    artwork: "/artwork/severance.jpg",
    poster: "/artwork/severance-poster.jpg",
  },
  {
    id: "the-bear",
    title: "The Bear",
    kind: "series",
    year: 2022,
    genres: ["Drama", "Comedy"],
    synopsis: "A talented chef returns to Chicago to run his family's restaurant, bringing an ambitious vision to a chaotic kitchen.",
    artwork: "/artwork/the-bear.jpg",
    poster: "/artwork/the-bear-poster.jpg",
    logo: { src: "/artwork/the-bear-logo.png", width: 1200, height: 275 },
  },
];

export const featuredTitles = [catalog[1], catalog[0], catalog[2], catalog[3]];

export function getTitle(id: string) {
  return catalog.find((title) => title.id === id);
}

export function getTitlesByKind(kind: MediaKind) {
  return catalog.filter((title) => title.kind === kind);
}

export function getRelatedTitles(id: string) {
  return catalog.filter((title) => title.id !== id).slice(0, 4);
}
