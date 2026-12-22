"use client";

import { useRef, useState, type CSSProperties } from "react";
import Image from "next/image";
import Link from "next/link";
import { Pause, Play, User, Volume2, VolumeX, X } from "lucide-react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import type { MediaTitle, TitleDetails, VideoItem } from "../types";
import { SeasonEpisodes } from "./season-episodes";
import styles from "./title-details-sections.module.css";

interface TitleDetailsSectionsProps {
  title: MediaTitle;
  details: TitleDetails;
}

type MediaTab = "videos" | "backdrops" | "posters";

function formatMoney(amount?: number) {
  if (!amount || amount <= 0) return "";
  if (amount >= 1_000_000_000) return `$${(amount / 1_000_000_000).toFixed(2)}B`;
  if (amount >= 1_000_000) return `$${Math.round(amount / 1_000_000)}M`;
  return new Intl.NumberFormat("en-US", { style: "currency", currency: "USD", maximumFractionDigits: 0 }).format(amount);
}

function formatDate(raw?: string) {
  if (!raw) return "";
  const parts = raw.split("-").map(Number);
  if (parts.length !== 3 || parts.some(Number.isNaN)) return raw;
  return new Date(parts[0], parts[1] - 1, parts[2]).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

export function TitleDetailsSections({ title, details }: TitleDetailsSectionsProps) {
  const [activeTab, setActiveTab] = useState<MediaTab>(
    details.media.videos.length > 0 ? "videos" : details.media.backdrops.length > 0 ? "backdrops" : "posters",
  );
  const [playingVideo, setPlayingVideo] = useState<VideoItem | null>(null);
  const [modalPaused, setModalPaused] = useState(false);
  const [modalMuted, setModalMuted] = useState(false);
  const [showAllCast, setShowAllCast] = useState(false);
  const wrapRef = useRef<HTMLDivElement>(null);
  const modalIframeRef = useRef<HTMLIFrameElement>(null);

  const sendModalCommand = (func: string) => {
    modalIframeRef.current?.contentWindow?.postMessage(
      JSON.stringify({ event: "command", func, args: [] }),
      "*",
    );
  };

  const toggleModalPlay = () => {
    const nextPaused = !modalPaused;
    setModalPaused(nextPaused);
    sendModalCommand(nextPaused ? "pauseVideo" : "playVideo");
  };

  const toggleModalMute = () => {
    const nextMuted = !modalMuted;
    setModalMuted(nextMuted);
    sendModalCommand(nextMuted ? "mute" : "unMute");
  };

  const openTrailer = (video: VideoItem) => {
    setModalPaused(false);
    setModalMuted(false);
    setPlayingVideo(video);
  };

  useGSAP(() => {
    if (!wrapRef.current || prefersReducedMotion()) return;

    const overview = wrapRef.current.querySelector("[data-detail-overview]");
    if (overview) {
      gsap.fromTo(
        overview.children,
        { opacity: 0, y: 18 },
        {
          opacity: 1,
          y: 0,
          duration: 0.78,
          stagger: 0.08,
          ease: motionEase,
          clearProps: "opacity,transform",
          scrollTrigger: { trigger: overview, start: "top 90%", once: true },
        },
      );
    }

    const castCards = wrapRef.current.querySelectorAll("[data-cast-card]");
    if (castCards.length) {
      gsap.fromTo(
        Array.from(castCards).slice(0, 12),
        { opacity: 0, y: 20 },
        {
          opacity: 1,
          y: 0,
          duration: 0.76,
          stagger: 0.035,
          ease: motionEase,
          clearProps: "opacity,transform",
          scrollTrigger: { trigger: castCards[0], start: "top 92%", once: true },
        },
      );
    }
  }, { scope: wrapRef, dependencies: [title.id] });

  const scorePercent = title.voteAverage && title.voteAverage > 0 ? Math.round(title.voteAverage * 10) : null;
  const trailer = details.media.videos.find((v) => v.type === "Trailer") ?? details.media.videos[0];
  const hasMedia = details.media.videos.length > 0 || details.media.backdrops.length > 0 || details.media.posters.length > 0;
  const castList = details.cast ?? [];
  const visibleCast = showAllCast ? castList : castList.slice(0, 12);

  // Merge multiple jobs for the same person (e.g. Christopher Nolan: Director · Writer).
  const mergedCrew = (details.crew ?? []).reduce<{ id: number; name: string; profile?: string; jobs: string[] }[]>(
    (acc, member) => {
      const existing = acc.find((item) => item.id === member.id);
      if (existing) {
        if (!existing.jobs.includes(member.job)) existing.jobs.push(member.job);
      } else {
        acc.push({ id: member.id, name: member.name, profile: member.profile, jobs: [member.job] });
      }
      return acc;
    },
    [],
  );

  return (
    <div className={styles.wrap} ref={wrapRef}>
      {/* Balanced two-column editorial overview */}
      <section className={styles.overview} aria-label="Details" data-detail-overview>
        <div className={styles.overviewMain}>
          {details.tagline && <p className={styles.tagline}>{details.tagline}</p>}

          <div className={styles.badgeBar}>
            {scorePercent !== null && (
              <div className={styles.scoreBadge} title="TMDB user score">
                <span className={styles.scoreRing} style={{ "--score": `${scorePercent}%` } as CSSProperties}>
                  <strong>{scorePercent}</strong>
                </span>
                <span className={styles.scoreLabel}>User score</span>
              </div>
            )}
            {details.certification && <span className={styles.cert}>{details.certification}</span>}
            {details.status && <span className={styles.pill}>{details.status}</span>}
            {trailer && (
              <button type="button" className={styles.trailerBtn} onClick={() => openTrailer(trailer)}>
                <Play size={12} fill="currentColor" aria-hidden />
                <span>Trailer</span>
              </button>
            )}
          </div>

          {mergedCrew.length > 0 && (
            <div className={styles.crewGrid}>
              {mergedCrew.map((member) => (
                <Link key={member.id} href={`/person/${member.id}`} className={styles.crewItem}>
                  <span className={styles.crewAvatar}>
                    {member.profile ? (
                      <Image src={member.profile} alt="" fill unoptimized sizes="40px" />
                    ) : (
                      <User size={15} strokeWidth={1.7} aria-hidden />
                    )}
                  </span>
                  <span className={styles.crewText}>
                    <strong>{member.name}</strong>
                    <em>{member.jobs.join(" · ")}</em>
                  </span>
                </Link>
              ))}
            </div>
          )}
        </div>

        <dl className={styles.facts}>
          {title.releaseDate && (
            <div><dt>Release</dt><dd>{formatDate(title.releaseDate)}</dd></div>
          )}
          {details.originalLanguage && (
            <div><dt>Language</dt><dd>{details.originalLanguage}</dd></div>
          )}
          {details.seasons ? (
            <div><dt>Seasons</dt><dd>{details.seasons} ({details.episodes} eps)</dd></div>
          ) : null}
          {formatMoney(details.budget) && (
            <div><dt>Budget</dt><dd>{formatMoney(details.budget)}</dd></div>
          )}
          {formatMoney(details.revenue) && (
            <div><dt>Revenue</dt><dd>{formatMoney(details.revenue)}</dd></div>
          )}
          {details.studios && details.studios.length > 0 && (
            <div><dt>Studios</dt><dd>{details.studios.slice(0, 3).join(", ")}</dd></div>
          )}
          {details.providers && details.providers.length > 0 && (
            <div>
              <dt>Streaming</dt>
              <dd className={styles.providerList}>
                {details.providers.map((p) => (
                  <span key={p.id} className={styles.providerInline} title={p.name}>
                    {p.logo && <Image src={p.logo} alt="" width={18} height={18} unoptimized />}
                    <span>{p.name}</span>
                  </span>
                ))}
              </dd>
            </div>
          )}
        </dl>
      </section>

      {title.kind === "series" && details.seasonList && details.seasonList.length > 0 && (
        <SeasonEpisodes key={title.id} titleId={title.id} seasons={details.seasonList} />
      )}

      {/* Spotlight vertical cast grid */}
      {castList.length > 0 && (
        <section className={styles.section} aria-label="Cast">
          <div className={styles.sectionHead}>
            <h2>Cast</h2>
            <span aria-hidden="true" />
            {castList.length > 12 && (
              <button
                type="button"
                className={styles.expandBtn}
                onClick={() => setShowAllCast((v) => !v)}
              >
                {showAllCast ? "Show less" : `All ${castList.length}`}
              </button>
            )}
          </div>

          <div className={styles.castGrid}>
            {visibleCast.map((member) => (
              <Link key={member.id} href={`/person/${member.id}`} className={styles.castCard} data-cast-card>
                {member.profile ? (
                  <Image src={member.profile} alt="" fill unoptimized sizes="(max-width: 700px) 44vw, 220px" />
                ) : (
                  <div className={styles.castFallback} aria-hidden="true">
                    <span className={styles.castAvatarRing}>
                      <User size={28} strokeWidth={1.35} />
                    </span>
                    <span className={styles.castFallbackMonogram}>{member.name.slice(0, 1)}</span>
                  </div>
                )}
                <div className={styles.castOverlay}>
                  <strong>{member.name}</strong>
                  {member.character && <span>{member.character}</span>}
                </div>
              </Link>
            ))}
          </div>
        </section>
      )}

      {/* Media gallery */}
      {hasMedia && (
        <section className={styles.section} aria-label="Media">
          <div className={styles.mediaHeader}>
            <h2>Media</h2>
            <div className={styles.tabs} role="tablist">
              {details.media.videos.length > 0 && (
                <button type="button" role="tab" aria-selected={activeTab === "videos"} onClick={() => setActiveTab("videos")}>
                  Videos <span>{details.media.videos.length}</span>
                </button>
              )}
              {details.media.backdrops.length > 0 && (
                <button type="button" role="tab" aria-selected={activeTab === "backdrops"} onClick={() => setActiveTab("backdrops")}>
                  Backdrops <span>{details.media.backdrops.length}</span>
                </button>
              )}
              {details.media.posters.length > 0 && (
                <button type="button" role="tab" aria-selected={activeTab === "posters"} onClick={() => setActiveTab("posters")}>
                  Posters <span>{details.media.posters.length}</span>
                </button>
              )}
            </div>
          </div>

          {activeTab === "videos" && (
            <div className={styles.mediaRow} data-lenis-prevent-horizontal>
              {details.media.videos.map((video) => (
                <button key={video.id} type="button" className={styles.videoCard} onClick={() => openTrailer(video)}>
                  <Image
                    src={`https://i.ytimg.com/vi/${video.key}/hqdefault.jpg`}
                    alt=""
                    fill
                    unoptimized
                    sizes="360px"
                  />
                  <span className={styles.videoPlay}><Play size={22} fill="currentColor" aria-hidden /></span>
                  <div className={styles.videoMeta}>
                    <span className={styles.videoType}>{video.type}</span>
                    <span className={styles.videoName}>{video.name}</span>
                  </div>
                </button>
              ))}
            </div>
          )}

          {activeTab === "backdrops" && (
            <div className={styles.mediaRow} data-lenis-prevent-horizontal>
              {details.media.backdrops.map((src, idx) => (
                <div key={src} className={styles.backdropItem}>
                  <Image src={src} alt={`${title.title} backdrop ${idx + 1}`} fill unoptimized sizes="480px" />
                </div>
              ))}
            </div>
          )}

          {activeTab === "posters" && (
            <div className={styles.posterRow} data-lenis-prevent-horizontal>
              {details.media.posters.map((src, idx) => (
                <div key={src} className={styles.posterItem}>
                  <Image src={src} alt={`${title.title} poster ${idx + 1}`} fill unoptimized sizes="220px" />
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      {/* Keywords */}
      {details.keywords && details.keywords.length > 0 && (
        <section className={styles.section} aria-label="Keywords">
          <div className={styles.keywords}>
            {details.keywords.map((word) => (
              <span key={word} className={styles.keyword}>{word}</span>
            ))}
          </div>
        </section>
      )}

      {/* Clean chromeless trailer modal — click anywhere to pause/play */}
      {playingVideo && (
        <div className={styles.modal} role="dialog" aria-modal="true" aria-label={playingVideo.name} onClick={() => setPlayingVideo(null)}>
          <div className={styles.modalInner} onClick={(e) => e.stopPropagation()}>
            <div className={styles.modalTop}>
              <span>{playingVideo.name}</span>
              <div className={styles.modalActions}>
                <button
                  type="button"
                  className={styles.modalClose}
                  aria-label={modalPaused ? "Play trailer" : "Pause trailer"}
                  title={modalPaused ? "Play trailer" : "Pause trailer"}
                  onClick={toggleModalPlay}
                >
                  {modalPaused ? <Play size={15} fill="currentColor" aria-hidden /> : <Pause size={15} fill="currentColor" aria-hidden />}
                </button>
                <button
                  type="button"
                  className={styles.modalClose}
                  aria-label={modalMuted ? "Unmute trailer" : "Mute trailer"}
                  title={modalMuted ? "Unmute trailer" : "Mute trailer"}
                  onClick={toggleModalMute}
                >
                  {modalMuted ? <VolumeX size={16} aria-hidden /> : <Volume2 size={16} aria-hidden />}
                </button>
                <button type="button" className={styles.modalClose} aria-label="Close trailer" onClick={() => setPlayingVideo(null)}>
                  <X size={18} aria-hidden />
                </button>
              </div>
            </div>
            <div className={styles.iframeWrap}>
              <iframe
                ref={modalIframeRef}
                src={`https://www.youtube-nocookie.com/embed/${playingVideo.key}?enablejsapi=1&autoplay=1&controls=0&disablekb=1&fs=0&modestbranding=1&rel=0&playsinline=1&iv_load_policy=3`}
                title={playingVideo.name}
                allow="autoplay; encrypted-media; picture-in-picture"
              />
              <button
                type="button"
                className={styles.videoClickSurface}
                onClick={toggleModalPlay}
                aria-label={modalPaused ? "Play trailer" : "Pause trailer"}
              />
            </div>
          </div>
        </div>
      )}
    </div>
  );
}
