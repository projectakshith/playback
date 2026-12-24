"use client";

import Image from "next/image";
import Link from "next/link";
import { Play, Star } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { SegmentLoader } from "@/components/ui/segment-loader";
import type { HubResponse, MediaTitle } from "../types";
import { MediaShelf } from "./media-shelf";
import styles from "./hub-view.module.css";

const API_BASE = (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/$/, "");

interface HubViewProps {
  section: "movies" | "shows" | "anime";
  label: string;
  initialHub: HubResponse;
}

export function HubView({ section, label, initialHub }: HubViewProps) {
  const [genre, setGenre] = useState(initialHub.genre || "All");
  const [hub, setHub] = useState<HubResponse>(initialHub);
  const [activeIndex, setActiveIndex] = useState(0);
  const [loading, setLoading] = useState(false);
  const cacheRef = useRef<Map<string, HubResponse>>(new Map([["All", initialHub]]));
  const abortRef = useRef<AbortController | null>(null);

  const heroItems = hub.hero.length ? hub.hero : (hub.shelves[0]?.titles.slice(0, 5) ?? []);
  const safeIndex = heroItems.length ? activeIndex % heroItems.length : 0;
  const active: MediaTitle | undefined = heroItems[safeIndex];

  useEffect(() => {
    if (heroItems.length <= 1) return;
    const timer = window.setInterval(() => {
      setActiveIndex((prev) => (prev + 1) % heroItems.length);
    }, 8000);
    return () => window.clearInterval(timer);
  }, [heroItems.length, genre]);

  const selectGenre = useCallback(async (nextGenre: string) => {
    if (nextGenre === genre) return;
    setGenre(nextGenre);
    setActiveIndex(0);

    const cached = cacheRef.current.get(nextGenre);
    if (cached) {
      setHub(cached);
      setLoading(false);
      return;
    }

    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setLoading(true);

    try {
      const qs = nextGenre === "All" ? "" : `?genre=${encodeURIComponent(nextGenre)}`;
      const res = await fetch(`${API_BASE}/api/hub/${section}${qs}`, {
        signal: controller.signal,
      });
      if (!res.ok) return;
      const data = (await res.json()) as HubResponse;
      cacheRef.current.set(nextGenre, data);
      if (!controller.signal.aborted) {
        setHub(data);
      }
    } catch {
      // Keep the current hub visible on aborted or transient failures.
    } finally {
      if (!controller.signal.aborted) setLoading(false);
    }
  }, [genre, section]);

  useEffect(() => () => abortRef.current?.abort(), []);

  const heroImg = active?.images?.heroOriginal || active?.images?.hero || active?.images?.backdrop || active?.backdrop || active?.artwork;
  const logoSrc = active?.logo?.src || active?.images?.logo || active?.images?.logoInline;
  const rating = active?.voteAverage && active.voteAverage > 0 ? active.voteAverage.toFixed(1) : null;
  const allGenres = ["All", ...hub.genres];

  return (
    <main className={styles.page}>
      {active && (
        <section className={styles.hero} aria-label={`${label} spotlight`}>
          {heroImg && (
            <div className={styles.backdrop} key={active.id} aria-hidden="true">
              <Image src={heroImg} alt="" fill unoptimized priority sizes="100vw" />
            </div>
          )}
          <div className={styles.vignette} aria-hidden="true" />

          <div className={`${styles.container} ${styles.heroInner}`}>
            <div className={styles.heroCopy} key={`copy-${active.id}`}>
              <span className={styles.eyebrow}>
                {label}
                {genre !== "All" && <> &middot; {genre}</>}
              </span>

              {logoSrc ? (
                <div className={styles.logoWrap}>
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img src={logoSrc} alt={active.title} className={styles.logo} />
                </div>
              ) : (
                <h1 className={styles.title}>{active.title}</h1>
              )}

              <div className={styles.meta}>
                {rating && (
                  <span className={styles.rating}>
                    <Star size={12} fill="currentColor" strokeWidth={0} aria-hidden />
                    {rating}
                  </span>
                )}
                {active.year > 0 && <span>{active.year}</span>}
                {active.duration && <span>{active.duration}</span>}
                {active.genres.slice(0, 3).map((g) => <span key={g}>{g}</span>)}
              </div>

              {active.synopsis && <p className={styles.synopsis}>{active.synopsis}</p>}

              <div className={styles.actions}>
                <Link href={`/watch/${active.id}`} className={styles.primaryBtn}>
                  <Play size={14} fill="currentColor" aria-hidden />
                  <span>Watch now</span>
                </Link>
                <Link href={`/title/${active.id}`} className={styles.secondaryBtn}>
                  More details
                </Link>
              </div>
            </div>

            {heroItems.length > 1 && (
              <div className={styles.dots} role="tablist" aria-label="Featured highlights">
                {heroItems.map((item, idx) => (
                  <button
                    key={item.id}
                    type="button"
                    role="tab"
                    aria-selected={idx === safeIndex}
                    aria-label={`Show ${item.title}`}
                    className={`${styles.dot} ${idx === safeIndex ? styles.dotActive : ""}`}
                    onClick={() => setActiveIndex(idx)}
                  />
                ))}
              </div>
            )}
          </div>
        </section>
      )}

      <nav className={styles.genreBar} aria-label={`${label} genres`}>
        <div className={`${styles.container} ${styles.genreInner}`} data-lenis-prevent-horizontal>
          {allGenres.map((item) => {
            const selected = item === genre;
            return (
              <button
                key={item}
                type="button"
                aria-pressed={selected}
                className={selected ? styles.genreActive : ""}
                onClick={() => void selectGenre(item)}
              >
                {item}
              </button>
            );
          })}
        </div>
      </nav>

      <div className={`${styles.container} ${styles.shelves} ${loading ? styles.shelvesLoading : ""}`}>
        {loading && (
          <div className={styles.loadingBar} aria-live="polite">
            <SegmentLoader size="sm" variant="whip" label={`Loading ${genre}`} />
          </div>
        )}
        {hub.shelves.map((shelf) => {
          const variant = shelf.kind === "ranked" || shelf.kind === "landscape" ? shelf.kind : "poster";
          return (
            <MediaShelf
              key={`${genre}-${shelf.id}`}
              id={shelf.id}
              heading={shelf.title}
              titles={shelf.titles}
              variant={variant}
            />
          );
        })}
      </div>
    </main>
  );
}
