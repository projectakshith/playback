"use client";

import { useMemo, useState } from "react";
import Image from "next/image";
import Link from "next/link";
import type { PersonCredit, PersonDetail } from "@/features/catalog/types";
import styles from "./person-view.module.css";

type CreditFilter = "all" | "movie" | "tv";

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

  const bio = person.biography ?? "";
  const isLongBio = bio.length > 520;
  const shownBio = isLongBio && !expanded ? `${bio.slice(0, 520).trimEnd()}…` : bio;

  const age = computeAge(person.birthday, person.deathday);

  const groupedCredits = useMemo(() => {
    const filtered = person.credits.filter((c) => filter === "all" || c.kind === filter);
    const groups: { label: string; items: PersonCredit[] }[] = [];
    const byLabel = new Map<string, PersonCredit[]>();

    for (const credit of filtered) {
      const label = credit.year && credit.year > 0 ? String(credit.year) : "Upcoming";
      let list = byLabel.get(label);
      if (!list) {
        list = [];
        byLabel.set(label, list);
        groups.push({ label, items: list });
      }
      list.push(credit);
    }

    return groups;
  }, [person.credits, filter]);

  return (
    <main className={`page-shell ${styles.page}`}>
      <div className={styles.layout}>
        <aside className={styles.sidebar}>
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
          <header className={styles.heading}>
            {person.knownForDepartment && <span className={styles.eyebrow}>{person.knownForDepartment}</span>}
            <h1>{person.name}</h1>
          </header>

          {bio && (
            <section className={styles.bioSection}>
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
            <section className={styles.section}>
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

          {person.credits.length > 0 && (
            <section className={styles.section}>
              <div className={styles.timelineHeader}>
                <div className={styles.sectionHead}>
                  <h2>Filmography</h2>
                  <span aria-hidden="true" />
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

              <div className={styles.timeline}>
                {groupedCredits.map((group) => (
                  <div key={group.label} className={styles.yearGroup}>
                    <div className={styles.yearRail}>
                      <span className={styles.yearLabel}>{group.label}</span>
                      <span className={styles.dot} aria-hidden="true" />
                    </div>
                    <div className={styles.yearItems}>
                      {group.items.map((credit, index) => (
                        <Link
                          key={`${credit.id}-${credit.job ?? credit.character ?? index}`}
                          href={`/title/${credit.id}`}
                          className={styles.creditCard}
                        >
                          <div className={styles.miniPoster}>
                            {credit.poster ? (
                              <Image src={credit.poster} alt="" fill unoptimized sizes="48px" />
                            ) : (
                              <span>{credit.title.slice(0, 1)}</span>
                            )}
                          </div>
                          <div className={styles.creditText}>
                            <strong>{credit.title}</strong>
                            {(credit.character || credit.job) && (
                              <span>
                                {credit.episodeCount ? `${credit.episodeCount} ep · ` : ""}
                                {credit.character ? `as ${credit.character}` : credit.job}
                              </span>
                            )}
                          </div>
                          <span className={styles.kindTag}>
                            {credit.kind === "tv" ? "Series" : "Movie"}
                          </span>
                        </Link>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            </section>
          )}
        </div>
      </div>
    </main>
  );
}
