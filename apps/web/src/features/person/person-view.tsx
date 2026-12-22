"use client";

import { useState } from "react";
import Image from "next/image";
import Link from "next/link";
import type { PersonDetail } from "@/features/catalog/types";
import styles from "./person-view.module.css";

export function PersonView({ person }: { person: PersonDetail }) {
  const [expanded, setExpanded] = useState(false);
  const bio = person.biography ?? "";
  const isLongBio = bio.length > 520;
  const shownBio = isLongBio && !expanded ? `${bio.slice(0, 520).trimEnd()}…` : bio;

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
            {person.knownForDepartment && (
              <div className={styles.infoItem}><span>Known for</span><strong>{person.knownForDepartment}</strong></div>
            )}
            <div className={styles.infoItem}><span>Known credits</span><strong>{person.creditCount}</strong></div>
            {person.birthday && (
              <div className={styles.infoItem}><span>Birthday</span><strong>{person.birthday}</strong></div>
            )}
            {person.deathday && (
              <div className={styles.infoItem}><span>Died</span><strong>{person.deathday}</strong></div>
            )}
            {person.placeOfBirth && (
              <div className={styles.infoItem}><span>Place of birth</span><strong>{person.placeOfBirth}</strong></div>
            )}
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
          <h1>{person.name}</h1>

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
              <h2>Known for</h2>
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
              <h2>Filmography</h2>
              <div className={styles.timeline}>
                {person.credits.map((credit, index) => (
                  <Link
                    key={`${credit.id}-${credit.job ?? credit.character ?? index}`}
                    href={`/title/${credit.id}`}
                    className={styles.creditRow}
                  >
                    <span className={styles.year}>{credit.year || "—"}</span>
                    <div className={styles.creditText}>
                      <strong>{credit.title}</strong>
                      {(credit.character || credit.job) && (
                        <span>
                          {credit.episodeCount ? `${credit.episodeCount} ep · ` : ""}
                          {credit.character ? `as ${credit.character}` : credit.job}
                        </span>
                      )}
                    </div>
                    <span className={styles.kindTag}>{credit.kind === "tv" ? "Series" : "Movie"}</span>
                  </Link>
                ))}
              </div>
            </section>
          )}
        </div>
      </div>
    </main>
  );
}
