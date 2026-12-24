"use client";

import Link from "next/link";
import Image from "next/image";
import { Play, Search, Star, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { SegmentLoader } from "@/components/ui/segment-loader";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import { MediaShelf } from "./media-shelf";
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
  const genres = useMemo(() => {
    const counts = new Map<string, number>();
    for (const title of pool) {
      for (const g of title.genres) counts.set(g, (counts.get(g) ?? 0) + 1);
    }
    const sorted = Array.from(counts.entries())
      .sort((a, b) => b[1] - a[1])
      .map(([name]) => name);
    return ["All", ...sorted];
  }, [pool]);
  const effectiveGenre = genres.includes(genre) ? genre : "All";

  const results = useMemo(() => pool.filter((title) => {
    const matchesGenre = effectiveGenre === "All" || title.genres.includes(effectiveGenre);
    if (useLiveSearch && remoteResults?.query === normalized) return matchesGenre;
    const searchable = [title.title, ...title.genres, String(title.year)].join(" ").toLowerCase();
    return matchesGenre && searchable.includes(normalized);
  }), [effectiveGenre, normalized, pool, remoteResults, useLiveSearch]);

  const showCurated = !search && !normalized && effectiveGenre === "All" && pool.length >= 6;
  const spotlight = useMemo(() => {
    if (!showCurated) return null;
    return pool.find((t) => Boolean(t.images?.hero || t.images?.backdrop || t.backdrop || t.artwork)) ?? pool[0];
  }, [pool, showCurated]);

  const curatedShelves = useMemo(() => {
    if (!showCurated) return [];
    const shelves: { id: string; title: string; items: MediaTitle[]; variant: "poster" | "landscape" }[] = [];

    const topRated = [...pool]
      .filter((t) => (t.voteAverage ?? 0) > 0)
      .sort((a, b) => (b.voteAverage ?? 0) - (a.voteAverage ?? 0))
      .slice(0, 12);
    if (topRated.length >= 4) {
      shelves.push({ id: "top-rated", title: "Top rated", items: topRated, variant: "poster" });
    }

    const recent = [...pool]
      .sort((a, b) => (b.year ?? 0) - (a.year ?? 0))
      .slice(0, 12);
    if (recent.length >= 4) {
      shelves.push({ id: "recent", title: "New & recent", items: recent, variant: "landscape" });
    }

    const genreCounts = new Map<string, MediaTitle[]>();
    for (const item of pool) {
      for (const g of item.genres.slice(0, 2)) {
        const list = genreCounts.get(g) ?? [];
        if (!list.some((existing) => existing.id === item.id)) list.push(item);
        genreCounts.set(g, list);
      }
    }
    const topGenres = Array.from(genreCounts.entries())
      .filter(([, items]) => items.length >= 3)
      .sort((a, b) => b[1].length - a[1].length)
      .slice(0, 4);

    for (const [name, items] of topGenres) {
      shelves.push({ id: `genre-${name.toLowerCase()}`, title: name, items, variant: "poster" });
    }
    return shelves;
  }, [pool, showCurated]);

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
        { opacity: 1, y: 0, duration: 0.68, stagger: 0.05, clearProps: "opacity,transform" },
        0,
      );
    }
    if (cards.length) {
      tl.fromTo(
        cards,
        { opacity: 0, y: 18 },
        { opacity: 1, y: 0, duration: 0.72, stagger: 0.025, clearProps: "opacity,transform" },
        0.08,
      );
    }
  }, { scope: pageRef, dependencies: [effectiveGenre] });

  const spotlightImg = spotlight?.images?.heroOriginal || spotlight?.images?.hero || spotlight?.images?.backdrop || spotlight?.backdrop || spotlight?.artwork;
  const spotlightRating = spotlight?.voteAverage && spotlight.voteAverage > 0 ? spotlight.voteAverage.toFixed(1) : null;

  return (
    <main className={`page-shell ${styles.page}`} ref={pageRef}>
      <div className={styles.top} data-catalog-head>
        <div>
          <h1>{heading}</h1>
          {!search && (
            <p className={styles.subtitle}>
              {effectiveGenre === "All"
                ? `Browse curated ${heading.toLowerCase()} by mood, rating, and genre.`
                : `${results.length} ${results.length === 1 ? "title" : "titles"} in ${effectiveGenre}`}
            </p>
          )}
        </div>
        {search && (
          <div className={styles.searchField}>
            <Search size={20} strokeWidth={1.8} aria-hidden />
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

      <div className={styles.tabs} aria-label="Filter by genre" data-lenis-prevent-horizontal data-catalog-head>
        {genres.slice(0, 10).map((item) => (
          <button key={item} type="button" aria-pressed={effectiveGenre === item} onClick={() => setGenre(item)}>
            {item}
          </button>
        ))}
      </div>

      {showCurated && spotlight ? (
        <div className={styles.curated}>
          <section className={styles.spotlight} aria-label={`Featured ${heading.toLowerCase()}`} data-catalog-head>
            {spotlightImg && (
              <div className={styles.spotlightBackdrop} aria-hidden="true">
                <Image src={spotlightImg} alt="" fill unoptimized priority sizes="100vw" />
              </div>
            )}
            <div className={styles.spotlightShade} aria-hidden="true" />
            <div className={styles.spotlightBody}>
              <span className={styles.spotlightEyebrow}>Featured {heading === "TV Shows" ? "series" : heading.toLowerCase().replace(/s$/, "")}</span>
              <h2>{spotlight.title}</h2>
              <div className={styles.spotlightMeta}>
                {spotlightRating && (
                  <span className={styles.spotlightRating}>
                    <Star size={11} fill="currentColor" strokeWidth={0} aria-hidden />
                    {spotlightRating}
                  </span>
                )}
                {spotlight.year > 0 && <span>{spotlight.year}</span>}
                {spotlight.genres.slice(0, 2).map((g) => <span key={g}>{g}</span>)}
              </div>
              {spotlight.synopsis && <p>{spotlight.synopsis}</p>}
              <div className={styles.spotlightActions}>
                <Link href={`/watch/${spotlight.id}`} className={styles.primaryBtn}>
                  <Play size={13} fill="currentColor" aria-hidden />
                  <span>Watch now</span>
                </Link>
                <Link href={`/title/${spotlight.id}`} className={styles.secondaryBtn}>
                  Details
                </Link>
              </div>
            </div>
          </section>

          <div className={styles.shelves}>
            {curatedShelves.map((shelf) => (
              <MediaShelf
                key={shelf.id}
                heading={shelf.title}
                titles={shelf.items}
                variant={shelf.variant}
              />
            ))}
          </div>

          <section className={styles.allSection} aria-label={`All ${heading}`}>
            <div className={styles.sectionHead}>
              <h2>All {heading.toLowerCase()}</h2>
              <span aria-hidden="true" />
              <em>{pool.length} titles</em>
            </div>
            <div className={styles.grid} data-catalog-grid>
              {pool.map((title) => <MediaCard key={title.id} title={title} variant="poster" />)}
            </div>
          </section>
        </div>
      ) : (
        <>
          {(search || effectiveGenre !== "All") && (
            <div className={styles.resultCount} aria-live="polite" data-catalog-head>
              {isWaitingForLive
                ? `Searching for "${query.trim()}"…`
                : `${results.length} ${results.length === 1 ? "title" : "titles"}`}
            </div>
          )}
          {results.length > 0 ? (
            <div className={styles.grid} data-catalog-grid>
              {results.map((title) => <MediaCard key={title.id} title={title} variant="poster" />)}
            </div>
          ) : isWaitingForLive ? (
            <div className={styles.loaderWrap}>
              <SegmentLoader size="md" variant="whip" label="Searching" />
            </div>
          ) : (
            <p className={styles.empty}>No titles match your search.</p>
          )}
        </>
      )}
    </main>
  );
}
