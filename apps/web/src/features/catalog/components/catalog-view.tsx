"use client";

import { Search, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { SegmentLoader } from "@/components/ui/segment-loader";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import styles from "./catalog-view.module.css";

const API_BASE = (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/$/, "");

interface CatalogViewProps {
  heading: string;
  titles: MediaTitle[];
  search?: boolean;
}

export function CatalogView({ heading, titles, search = false }: CatalogViewProps) {
  const [query, setQuery] = useState("");
  const [genre, setGenre] = useState("All");
  const [remoteResults, setRemoteResults] = useState<{ query: string; items: MediaTitle[] } | null>(null);
  const [searching, setSearching] = useState(false);
  const pageRef = useRef<HTMLElement>(null);

  const normalized = query.trim().toLowerCase();
  const useLiveSearch = search && normalized.length >= 2;

  useEffect(() => {
    if (!useLiveSearch) return;
    const target = query.trim();
    const controller = new AbortController();

    const timer = window.setTimeout(async () => {
      setSearching(true);
      try {
        const res = await fetch(`${API_BASE}/api/search?q=${encodeURIComponent(target)}`, {
          signal: controller.signal,
        });
        if (!res.ok) return;
        const data = (await res.json()) as { titles?: MediaTitle[] };
        setRemoteResults({ query: target.toLowerCase(), items: data.titles ?? [] });
      } catch {
        // Ignore aborted or transient fetch errors.
      } finally {
        if (!controller.signal.aborted) setSearching(false);
      }
    }, 240);

    return () => {
      window.clearTimeout(timer);
      controller.abort();
    };
  }, [query, useLiveSearch]);

  const pool = useLiveSearch && remoteResults?.query === normalized ? remoteResults.items : titles;
  const genres = ["All", ...new Set(pool.flatMap((title) => title.genres))];
  const effectiveGenre = genres.includes(genre) ? genre : "All";

  const results = pool.filter((title) => {
    const matchesGenre = effectiveGenre === "All" || title.genres.includes(effectiveGenre);
    if (useLiveSearch && remoteResults?.query === normalized) return matchesGenre;
    const searchable = [title.title, ...title.genres, String(title.year)].join(" ").toLowerCase();
    return matchesGenre && searchable.includes(normalized);
  });

  const isWaitingForLive = useLiveSearch && (searching || remoteResults?.query !== normalized);

  useGSAP(() => {
    if (!pageRef.current || prefersReducedMotion()) return;
    const head = pageRef.current.querySelectorAll("[data-catalog-head]");
    const cards = Array.from(pageRef.current.querySelectorAll("[data-catalog-grid] > *")).slice(0, 18);
    const tl = gsap.timeline({ defaults: { ease: motionEase } });

    if (head.length) {
      tl.fromTo(
        head,
        { opacity: 0, y: 14 },
        { opacity: 1, y: 0, duration: 0.72, stagger: 0.055, clearProps: "opacity,transform" },
        0,
      );
    }
    if (cards.length) {
      tl.fromTo(
        cards,
        { opacity: 0, y: 18 },
        { opacity: 1, y: 0, duration: 0.74, stagger: 0.025, clearProps: "opacity,transform" },
        0.08,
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
              onChange={(event) => {
                setQuery(event.target.value);
                setGenre("All");
              }}
            />
            {query && (
              <button
                type="button"
                aria-label="Clear search"
                onClick={() => {
                  setQuery("");
                  setGenre("All");
                }}
              >
                <X size={18} aria-hidden />
              </button>
            )}
          </div>
        )}
      </div>
      <div className={styles.filters} aria-label="Filter by genre" data-lenis-prevent-horizontal data-catalog-head>
        {genres.map((item) => (
          <button key={item} type="button" aria-pressed={effectiveGenre === item} onClick={() => setGenre(item)}>{item}</button>
        ))}
      </div>
      <div className={styles.resultCount} aria-live="polite" data-catalog-head>
        {isWaitingForLive
          ? `Searching for "${query.trim()}"…`
          : `${results.length} ${results.length === 1 ? "title" : "titles"}`}
      </div>
      {results.length > 0 ? (
        <div className={styles.grid} data-catalog-grid>
          {results.map((title) => <MediaCard key={title.id} title={title} variant="poster" />)}
        </div>
      ) : isWaitingForLive ? (
        <div style={{ display: "grid", placeItems: "center", minHeight: 220 }}>
          <SegmentLoader size="md" variant="whip" label="Searching" />
        </div>
      ) : (
        <p className={styles.empty}>No titles match your search.</p>
      )}
    </main>
  );
}
