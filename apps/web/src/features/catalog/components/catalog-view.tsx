"use client";

import { Search, X } from "lucide-react";
import { useState } from "react";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import styles from "./catalog-view.module.css";

interface CatalogViewProps {
  heading: string;
  titles: MediaTitle[];
  search?: boolean;
}

export function CatalogView({ heading, titles, search = false }: CatalogViewProps) {
  const [query, setQuery] = useState("");
  const [genre, setGenre] = useState("All");
  const genres = ["All", ...new Set(titles.flatMap((title) => title.genres))];
  const normalized = query.trim().toLowerCase();
  const results = titles.filter((title) => {
    const searchable = [title.title, ...title.genres, String(title.year)].join(" ").toLowerCase();
    return (genre === "All" || title.genres.includes(genre)) && searchable.includes(normalized);
  });

  return (
    <main className={`page-shell ${styles.page}`}>
      <div className={styles.top}>
        <h1>{heading}</h1>
        {search && (
          <div className={styles.searchField}>
            <Search size={21} strokeWidth={1.8} aria-hidden />
            <input
              aria-label="Search titles"
              type="search"
              placeholder="Search movies, TV shows..."
              value={query}
              onChange={(event) => setQuery(event.target.value)}
            />
            {query && <button type="button" aria-label="Clear search" onClick={() => setQuery("")}><X size={18} aria-hidden /></button>}
          </div>
        )}
      </div>
      <div className={styles.filters} aria-label="Filter by genre" data-lenis-prevent-horizontal>
        {genres.map((item) => (
          <button key={item} type="button" aria-pressed={genre === item} onClick={() => setGenre(item)}>{item}</button>
        ))}
      </div>
      <div className={styles.resultCount} aria-live="polite">
        {results.length} {results.length === 1 ? "title" : "titles"}
      </div>
      {results.length > 0 ? (
        <div className={styles.grid}>
          {results.map((title) => <MediaCard key={title.id} title={title} variant="poster" />)}
        </div>
      ) : <p className={styles.empty}>No titles match your search.</p>}
    </main>
  );
}
