"use client";

import { useMemo, useRef, useState } from "react";
import Image from "next/image";
import Link from "next/link";
import { ChevronLeft, ChevronRight, Film, Tv } from "lucide-react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import { useScrollFade } from "@/components/motion/use-scroll-fade";
import type { PersonCredit, PersonDetail } from "@/features/catalog/types";
import styles from "./person-view.module.css";

type CreditFilter = "all" | "movie" | "tv";

interface MergedCredit extends PersonCredit {
  roles: string[];
}

function parseDate(raw?: string): Date | null {
  if (!raw) return null;
  const parts = raw.split("-").map(Number);
  if (parts.length !== 3 || parts.some(Number.isNaN)) return null;
  return new Date(parts[0], parts[1] - 1, parts[2]);
}

function formatDate(raw?: string): string {
  const d = parseDate(raw);
  if (!d) return raw ?? "";
  return d.toLocaleDateString("en-US", { month: "long", day: "numeric", year: "numeric" });
}

function computeAge(birthday?: string, deathday?: string): number | null {
  const birth = parseDate(birthday);
  if (!birth) return null;
  const end = parseDate(deathday) ?? new Date();
  let age = end.getFullYear() - birth.getFullYear();
  const m = end.getMonth() - birth.getMonth();
  if (m < 0 || (m === 0 && end.getDate() < birth.getDate())) {
    age -= 1;
  }
  return age >= 0 ? age : null;
}

export function PersonView({ person }: { person: PersonDetail }) {
  const [expanded, setExpanded] = useState(false);
  const [filter, setFilter] = useState<CreditFilter>("all");
  const pageRef = useRef<HTMLElement>(null);
  const timelineRef = useRef<HTMLDivElement>(null);
  const { canLeft, canRight, maskStyle } = useScrollFade(timelineRef, filter);

  useGSAP(() => {
    if (!pageRef.current || prefersReducedMotion()) return;

    const intro = gsap.timeline({ defaults: { ease: motionEase } });
    const sidebar = pageRef.current.querySelector("[data-person-sidebar]");
    const mainItems = pageRef.current.querySelectorAll("[data-person-reveal]");

    if (sidebar) {
      intro.fromTo(
        sidebar,
        { opacity: 0, y: 22, scale: 0.96, filter: "blur(12px)" },
        { opacity: 1, y: 0, scale: 1, filter: "blur(0px)", duration: 1.05, clearProps: "opacity,transform,filter" },
        0,
      );
    }
    if (mainItems.length) {
      intro.fromTo(
        mainItems,
        { opacity: 0, y: 18, filter: "blur(8px)" },
        { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.9, stagger: 0.08, clearProps: "opacity,transform,filter" },
        0.08,
      );
    }

    const timelineSection = pageRef.current.querySelector("[data-person-timeline]");
    if (timelineSection) {
      gsap.fromTo(
        timelineSection,
        { opacity: 0, y: 24, filter: "blur(8px)" },
        {
          opacity: 1,
          y: 0,
          filter: "blur(0px)",
          duration: 0.95,
          ease: motionEase,
          clearProps: "opacity,transform,filter",
          scrollTrigger: { trigger: timelineSection, start: "top 92%", once: true },
        },
      );
    }
  }, { scope: pageRef, dependencies: [person.id] });

  const scrollTimeline = (direction: number) => {
    if (!timelineRef.current) return;
    const distance = Math.max(360, timelineRef.current.clientWidth * 0.72);
    timelineRef.current.scrollBy({ left: direction * distance, behavior: "smooth" });
  };

  const bio = person.biography ?? "";
  const isLongBio = bio.length > 520;
  const shownBio = isLongBio && !expanded ? `${bio.slice(0, 520).trimEnd()}…` : bio;

  const age = computeAge(person.birthday, person.deathday);

  const visibleCount = useMemo(() => {
    const ids = new Set<string>();
    for (const c of person.credits) {
      if (filter === "all" || c.kind === filter) ids.add(c.id);
    }
    return ids.size;
  }, [person.credits, filter]);

  // Deduplicate titles with multiple credits (e.g. Director + Producer) into crisp year-grouped poster grids.
  const groupedCredits = useMemo(() => {
    const filtered = person.credits.filter((c) => filter === "all" || c.kind === filter);
    const groups: { label: string; items: MergedCredit[] }[] = [];
    const byLabel = new Map<string, Map<string, MergedCredit>>();

    for (const credit of filtered) {
      const label = credit.year && credit.year > 0 ? String(credit.year) : "Upcoming";
      let yearMap = byLabel.get(label);
      if (!yearMap) {
        yearMap = new Map();
        byLabel.set(label, yearMap);
        groups.push({ label, items: [] });
      }
      const role = credit.character || credit.job || "";
      const existing = yearMap.get(credit.id);
      if (existing) {
        if (role && !existing.roles.includes(role)) {
          existing.roles.push(role);
        }
      } else {
        const merged: MergedCredit = {
          ...credit,
          roles: role ? [role] : [],
        };
        yearMap.set(credit.id, merged);
        groups[groups.length - 1].items.push(merged);
      }
    }

    return groups;
  }, [person.credits, filter]);

  return (
    <main className={`page-shell ${styles.page}`} ref={pageRef}>
      <div className={styles.layout}>
        <aside className={styles.sidebar} data-person-sidebar>
          <div className={styles.portrait}>
            {person.profile ? (
              <Image src={person.profile} alt={person.name} fill priority unoptimized sizes="340px" />
            ) : (
              <span className={styles.initials}>{person.name.slice(0, 1)}</span>
            )}
          </div>

          <div className={styles.infoBlock}>
            <h2>Personal info</h2>
            <div className={styles.infoGrid}>
              {person.knownForDepartment && (
                <div className={styles.infoItem}>
                  <span>Known for</span>
                  <strong>{person.knownForDepartment}</strong>
                </div>
              )}
              <div className={styles.infoItem}>
                <span>Credits</span>
                <strong>{person.creditCount}</strong>
              </div>
              {person.birthday && (
                <div className={`${styles.infoItem} ${styles.fullWidth}`}>
                  <span>Born</span>
                  <strong>
                    {formatDate(person.birthday)}
                    {age !== null && !person.deathday && <em> · {age} yrs</em>}
                  </strong>
                </div>
              )}
              {person.deathday && (
                <div className={`${styles.infoItem} ${styles.fullWidth}`}>
                  <span>Died</span>
                  <strong>
                    {formatDate(person.deathday)}
                    {age !== null && <em> · {age} yrs</em>}
                  </strong>
                </div>
              )}
              {person.placeOfBirth && (
                <div className={`${styles.infoItem} ${styles.fullWidth}`}>
                  <span>From</span>
                  <strong>{person.placeOfBirth}</strong>
                </div>
              )}
            </div>

            {person.links && (person.links.imdbId || person.links.instagram || person.links.twitter) && (
              <div className={styles.links}>
                {person.links.imdbId && (
                  <a href={`https://www.imdb.com/name/${person.links.imdbId}`} target="_blank" rel="noreferrer">IMDb</a>
                )}
                {person.links.instagram && (
                  <a href={`https://instagram.com/${person.links.instagram}`} target="_blank" rel="noreferrer">Instagram</a>
                )}
                {person.links.twitter && (
                  <a href={`https://x.com/${person.links.twitter}`} target="_blank" rel="noreferrer">X</a>
                )}
              </div>
            )}
          </div>
        </aside>

        <div className={styles.main}>
          <header className={styles.heading} data-person-reveal>
            {person.knownForDepartment && <span className={styles.eyebrow}>{person.knownForDepartment}</span>}
            <h1>{person.name}</h1>
          </header>

          {bio && (
            <section className={styles.bioSection} data-person-reveal>
              <h2>Biography</h2>
              <p className={styles.bio}>{shownBio}</p>
              {isLongBio && (
                <button type="button" className={styles.readMore} onClick={() => setExpanded((v) => !v)}>
                  {expanded ? "Show less" : "Read more"}
                </button>
              )}
            </section>
          )}

          {person.knownFor.length > 0 && (
            <section className={styles.section} data-person-reveal>
              <div className={styles.sectionHead}>
                <h2>Known for</h2>
                <span aria-hidden="true" />
              </div>
              <div className={styles.knownRow} data-lenis-prevent-horizontal>
                {person.knownFor.map((credit) => (
                  <Link key={credit.id} href={`/title/${credit.id}`} className={styles.knownCard}>
                    <div className={styles.knownPoster}>
                      {credit.poster && <Image src={credit.poster} alt="" fill unoptimized sizes="180px" />}
                    </div>
                    <span>{credit.title}</span>
                  </Link>
                ))}
              </div>
            </section>
          )}
        </div>
      </div>

      {person.credits.length > 0 && (
        <section className={styles.fullTimeline} data-person-timeline>
          <div className={styles.timelineHeader}>
            <div className={styles.sectionHead}>
              <h2>Filmography</h2>
              <span className={styles.timelineMeta}>{visibleCount} {visibleCount === 1 ? "title" : "titles"}</span>
              <span className={styles.headRule} aria-hidden="true" />
            </div>
            <div className={styles.filters} role="tablist" aria-label="Filter filmography">
              {(["all", "movie", "tv"] as const).map((key) => (
                <button
                  key={key}
                  type="button"
                  role="tab"
                  aria-selected={filter === key}
                  onClick={() => setFilter(key)}
                >
                  {key === "all" ? "All" : key === "movie" ? "Movies" : "Series"}
                </button>
              ))}
            </div>
          </div>

          <div className={styles.timelineWrap}>
            {canLeft && (
              <button
                type="button"
                className={`${styles.railNav} ${styles.railPrev}`}
                aria-label="Scroll timeline left"
                onClick={() => scrollTimeline(-1)}
              >
                <ChevronLeft size={20} strokeWidth={1.8} aria-hidden />
              </button>
            )}

            <div className={styles.timeline} style={maskStyle} ref={timelineRef} data-lenis-prevent-horizontal>
              {groupedCredits.map((group) => (
                <div key={group.label} className={styles.yearColumn}>
                  <div className={styles.yearNode}>
                    <span className={styles.yearLabel}>{group.label}</span>
                    <span className={styles.dot} aria-hidden="true" />
                  </div>
                  <div className={styles.yearTrack}>
                    {group.items.map((credit) => (
                      <Link
                        key={credit.id}
                        href={`/title/${credit.id}`}
                        className={styles.creditTile}
                      >
                        <div className={styles.tilePoster}>
                          {credit.poster ? (
                            <Image src={credit.poster} alt="" fill unoptimized sizes="170px" />
                          ) : (
                            <div className={styles.fallbackPoster}>
                              <span className={styles.fallbackIcon} aria-hidden="true">
                                {credit.kind === "tv" ? <Tv size={18} strokeWidth={1.5} /> : <Film size={18} strokeWidth={1.5} />}
                              </span>
                              <span className={styles.fallbackRule} aria-hidden="true" />
                              <span className={styles.fallbackTitle}>{credit.title}</span>
                              <span className={styles.fallbackNote}>No poster</span>
                            </div>
                          )}
                          <span className={styles.kindBadge}>
                            {credit.kind === "tv" ? "Series" : "Movie"}
                          </span>
                        </div>
                        <div className={styles.tileInfo}>
                          <strong>{credit.title}</strong>
                          {credit.roles.length > 0 && (
                            <span>{credit.roles.slice(0, 2).join(" · ")}</span>
                          )}
                        </div>
                      </Link>
                    ))}
                  </div>
                </div>
              ))}
            </div>

            {canRight && (
              <button
                type="button"
                className={`${styles.railNav} ${styles.railNext}`}
                aria-label="Scroll timeline right"
                onClick={() => scrollTimeline(1)}
              >
                <ChevronRight size={20} strokeWidth={1.8} aria-hidden />
              </button>
            )}
          </div>
        </section>
      )}
    </main>
  );
}
