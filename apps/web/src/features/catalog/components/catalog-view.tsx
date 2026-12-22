"use client";

import { Search, X } from "lucide-react";
import { useRef, useState } from "react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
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
  const pageRef = useRef<HTMLElement>(null);
  const genres = ["All", ...new Set(titles.flatMap((title) => title.genres))];
  const normalized = query.trim().toLowerCase();
  const results = titles.filter((title) => {
    const searchable = [title.title, ...title.genres, String(title.year)].join(" ").toLowerCase();
    return (genre === "All" || title.genres.includes(genre)) && searchable.includes(normalized);
  });

  useGSAP(() => {
    if (!pageRef.current || prefersReducedMotion()) return;
    const head = pageRef.current.querySelectorAll("[data-catalog-head]");
    const cards = Array.from(pageRef.current.querySelectorAll("[data-catalog-grid] > *")).slice(0, 18);
    const tl = gsap.timeline({ defaults: { ease: motionEase } });

    if (head.length) {
      tl.fromTo(
        head,
        { opacity: 0, y: 16, filter: "blur(8px)" },
        { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.82, stagger: 0.065, clearProps: "opacity,transform,filter" },
        0,
      );
    }
    if (cards.length) {
      tl.fromTo(
        cards,
        { opacity: 0, y: 20, filter: "blur(8px)" },
        { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.84, stagger: 0.032, clearProps: "opacity,transform,filter" },
        0.1,
      );
    }
  }, { scope: pageRef });

  return (
    <main className={`page-shell ${styles.page}`} ref={pageRef}>
      <div className={styles.top} data-catalog-head>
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
      <div className={styles.filters} aria-label="Filter by genre" data-lenis-prevent-horizontal data-catalog-head>
        {genres.map((item) => (
          <button key={item} type="button" aria-pressed={genre === item} onClick={() => setGenre(item)}>{item}</button>
        ))}
      </div>
      <div className={styles.resultCount} aria-live="polite" data-catalog-head>
        {results.length} {results.length === 1 ? "title" : "titles"}
      </div>
      {results.length > 0 ? (
        <div className={styles.grid} data-catalog-grid>
          {results.map((title) => <MediaCard key={title.id} title={title} variant="poster" />)}
        </div>
      ) : <p className={styles.empty}>No titles match your search.</p>}
    </main>
  );
}
