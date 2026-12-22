"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { ChevronDown, ChevronLeft, ChevronRight } from "lucide-react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { useScrollFade } from "@/components/motion/use-scroll-fade";
import { MediaCard } from "@/features/catalog/components/media-card";
import type { MediaTitle } from "@/features/catalog/types";
import { useContinueWatching } from "@/features/player/continue-watching-store";
import styles from "./because-you-watched-shelf.module.css";

const API_BASE = (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/$/, "");

interface SeedOption {
  id: string;
  title: string;
}

interface BecauseYouWatchedShelfProps {
  fallbackSeeds: MediaTitle[];
  initialRelated?: MediaTitle[];
}

export function BecauseYouWatchedShelf({ fallbackSeeds, initialRelated = [] }: BecauseYouWatchedShelfProps) {
  const watched = useContinueWatching();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [menuOpen, setMenuOpen] = useState(false);
  const [cache, setCache] = useState<Record<string, MediaTitle[]>>(() => {
    const first = fallbackSeeds[0];
    return first && initialRelated.length > 0 ? { [first.id]: initialRelated } : {};
  });
  const [loadingId, setLoadingId] = useState<string | null>(null);

  const sectionRef = useRef<HTMLElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const railRef = useRef<HTMLDivElement>(null);

  const seedOptions = useMemo<SeedOption[]>(() => {
    const seen = new Set<string>();
    const list: SeedOption[] = [];
    for (const item of watched) {
      if (!seen.has(item.id)) {
        seen.add(item.id);
        list.push({ id: item.id, title: item.title });
      }
    }
    for (const item of fallbackSeeds) {
      if (!seen.has(item.id)) {
        seen.add(item.id);
        list.push({ id: item.id, title: item.title });
      }
    }
    return list.slice(0, 8);
  }, [watched, fallbackSeeds]);

  const activeSeed = useMemo(
    () => seedOptions.find((s) => s.id === selectedId) ?? seedOptions[0] ?? null,
    [seedOptions, selectedId],
  );

  const activeId = activeSeed?.id ?? "";
  const items = cache[activeId] ?? [];
  const { canLeft, canRight, maskStyle } = useScrollFade(railRef, `${activeId}:${items.length}`);

  useEffect(() => {
    if (!activeId || activeId in cache) return;
    let alive = true;
    const targetId = activeId;

    fetch(`${API_BASE}/api/titles/${encodeURIComponent(targetId)}`)
      .then((res) => (res.ok ? res.json() : null))
      .then((data: { related?: MediaTitle[] } | null) => {
        if (!alive) return;
        setCache((prev) => ({ ...prev, [targetId]: data?.related ?? [] }));
        setLoadingId((curr) => (curr === targetId ? null : curr));
      })
      .catch(() => {
        if (!alive) return;
        setCache((prev) => ({ ...prev, [targetId]: [] }));
        setLoadingId((curr) => (curr === targetId ? null : curr));
      });

    return () => {
      alive = false;
    };
  }, [activeId, cache]);

  useEffect(() => {
    if (!menuOpen) return;
    const onOutside = (event: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(event.target as Node)) {
        setMenuOpen(false);
      }
    };
    window.addEventListener("mousedown", onOutside);
    return () => window.removeEventListener("mousedown", onOutside);
  }, [menuOpen]);

  useGSAP(() => {
    if (!sectionRef.current || prefersReducedMotion()) return;
    const head = sectionRef.current.querySelector("[data-byw-head]");
    const cards = Array.from(railRef.current?.children ?? []).slice(0, 8);
    const tl = gsap.timeline({
      scrollTrigger: { trigger: sectionRef.current, start: "top 92%", once: true },
    });
    if (head) {
      tl.fromTo(head, { opacity: 0, y: 14, filter: "blur(6px)" }, { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.78, ease: motionEase, clearProps: "opacity,transform,filter" }, 0);
    }
    if (cards.length) {
      tl.fromTo(cards, { opacity: 0, y: 20, filter: "blur(8px)" }, { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.88, stagger: 0.05, ease: motionEase, clearProps: "opacity,transform,filter" }, 0.08);
    }
  }, { scope: sectionRef });

  if (!activeSeed) return null;

  const isLoading = loadingId === activeId || !(activeId in cache);
  const labelPrefix = watched.some((w) => w.id === activeSeed.id)
    ? "Because you watched"
    : "More like";

  const scrollRail = (dir: number) => {
    if (!railRef.current) return;
    railRef.current.scrollBy({ left: dir * Math.max(320, railRef.current.clientWidth * 0.72), behavior: "smooth" });
  };

  return (
    <section id="because-you-watched" ref={sectionRef} className={styles.section} aria-label={`${labelPrefix} ${activeSeed.title}`}>
      <div className={styles.header} data-byw-head>
        <div className={styles.headingWrap} ref={menuRef}>
          <h2>
            <span>{labelPrefix} </span>
            <strong className={styles.accentTitle}>{activeSeed.title}</strong>
          </h2>
          {seedOptions.length > 1 && (
            <button
              type="button"
              className={`${styles.pickerBtn} ${menuOpen ? styles.pickerOpen : ""}`}
              aria-haspopup="listbox"
              aria-expanded={menuOpen}
              aria-label="Choose a different title"
              onClick={() => setMenuOpen((v) => !v)}
            >
              <ChevronDown size={15} strokeWidth={2.2} aria-hidden />
            </button>
          )}
          {menuOpen && (
            <div className={styles.menu} role="listbox" aria-label="Choose seed title">
              {seedOptions.map((option) => (
                <button
                  key={option.id}
                  type="button"
                  role="option"
                  aria-selected={option.id === activeSeed.id}
                  className={styles.menuOption}
                  onClick={() => {
                    if (!(option.id in cache)) setLoadingId(option.id);
                    setSelectedId(option.id);
                    setMenuOpen(false);
                  }}
                >
                  {option.title}
                </button>
              ))}
            </div>
          )}
        </div>

        <div className={styles.arrows}>
          <button
            type="button"
            className={styles.arrowBtn}
            aria-label="Scroll recommendations left"
            disabled={!canLeft}
            onClick={() => scrollRail(-1)}
          >
            <ChevronLeft size={16} strokeWidth={2} aria-hidden />
          </button>
          <button
            type="button"
            className={styles.arrowBtn}
            aria-label="Scroll recommendations right"
            disabled={!canRight}
            onClick={() => scrollRail(1)}
          >
            <ChevronRight size={16} strokeWidth={2} aria-hidden />
          </button>
        </div>
      </div>

      {isLoading ? (
        <div className={styles.skeletonRow} aria-hidden="true">
          {Array.from({ length: 7 }).map((_, i) => (
            <span key={i} className={styles.skeletonCard} />
          ))}
        </div>
      ) : items.length > 0 ? (
        <div key={activeId} className={styles.rail} ref={railRef} style={maskStyle} data-lenis-prevent-horizontal>
          {items.map((title) => (
            <MediaCard key={title.id} title={title} variant="poster" />
          ))}
        </div>
      ) : (
        <p className={styles.empty}>No related picks found yet for this title.</p>
      )}
    </section>
  );
}
