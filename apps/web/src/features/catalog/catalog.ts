import type { MediaKind, MediaTitle } from "./types";

export const catalog: MediaTitle[] = [
  {
    id: "dune-part-two",
    title: "Dune: Part Two",
    displayTitle: "Dune",
    subtitle: "Part Two",
    kind: "movie",
    year: 2024,
    duration: "2h 46m",
    genres: ["Sci-fi", "Adventure"],
    synopsis: "Paul Atreides unites with Chani and the Fremen, facing a choice between love and the fate of an entire universe.",
    artwork: "/artwork/dune.jpg",
    artworkPosition: "50% 62%",
  },
  {
    id: "spider-man-brand-new-day",
    title: "Spider-Man: Brand New Day",
    displayTitle: "Spider-Man",
    subtitle: "Brand New Day",
    kind: "movie",
    year: 2026,
    genres: ["Action", "Adventure"],
    synopsis: "Peter Parker starts a new chapter in New York City as Spider-Man, carrying the weight of a life the world has forgotten.",
    artwork: "/artwork/spider-man.jpg",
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
  },
  {
    id: "severance",
    title: "Severance",
    kind: "series",
    year: 2022,
    genres: ["Thriller", "Sci-fi"],
    synopsis: "Employees at a mysterious company undergo a procedure that separates their work memories from their lives outside the office.",
    artwork: "/artwork/severance.jpg",
  },
  {
    id: "the-bear",
    title: "The Bear",
    kind: "series",
    year: 2022,
    genres: ["Drama", "Comedy"],
    synopsis: "A talented chef returns to Chicago to run his family's restaurant, bringing an ambitious vision to a chaotic kitchen.",
    artwork: "/artwork/the-bear.jpg",
  },
];

export const featuredTitles = catalog.slice(0, 3);

export function getTitle(id: string) {
  return catalog.find((title) => title.id === id);
}

export function getTitlesByKind(kind: MediaKind) {
  return catalog.filter((title) => title.kind === kind);
}
