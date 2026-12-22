"use client";

import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import Image from "next/image";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { ArrowLeft, Pause, Play, Star, Volume2, VolumeX } from "lucide-react";
import type { MediaTitle } from "../types";
import { MediaCard } from "./media-card";
import { adaptTMDBImage, useSlowConnection } from "../image-url";
import { TitleLogo } from "./title-logo";
import { WatchlistButton } from "@/features/watchlist/watchlist-button";
import { prefetchPlaybackPlan } from "@/features/player/playback-cache";
import { gsap, isOpeningFilm, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import styles from "./title-scene.module.css";

interface TitleSceneProps {
  title: MediaTitle;
  related: MediaTitle[];
  playControl: ReactNode;
  backHref?: string;
  backLabel?: string;
  certification?: string;
  status?: string;
  trailerKey?: string;
  afterHero?: ReactNode;
}

export function TitleScene({
  title,
  related,
  playControl,
  backHref,
  backLabel,
  certification,
  status,
  trailerKey,
  afterHero,
}: TitleSceneProps) {
  const router = useRouter();
  const scene = useRef<HTMLDivElement>(null);
  const iframeRef = useRef<HTMLIFrameElement>(null);
  const [logoReady, setLogoReady] = useState(!title.logo?.src);
  const [backdropReady, setBackdropReady] = useState(false);
  const [belowFoldReady, setBelowFoldReady] = useState(false);
  const [showTrailer, setShowTrailer] = useState(false);
  const [trailerReady, setTrailerReady] = useState(false);
  const [trailerPaused, setTrailerPaused] = useState(false);
  const [muted, setMuted] = useState(true);

  const slowNet = useSlowConnection();
  const isSeries = title.kind === "series" || title.id.startsWith("tv-");
  const handleLogoReady = useCallback(() => setLogoReady(true), []);

  // Phase 1 -> 2 safety valve: always unlock backdrop within 450ms even on slow logo CDN.
  useEffect(() => {
    if (logoReady) return;
    const timer = window.setTimeout(() => setLogoReady(true), 450);
    return () => window.clearTimeout(timer);
  }, [logoReady]);

  // Phase 2 -> 3: unlock below-the-fold media right after backdrop loads (max 1400ms safety valve).
  useEffect(() => {
    if (belowFoldReady) return;
    if (backdropReady) {
      const raf = window.requestAnimationFrame(() => setBelowFoldReady(true));
      return () => window.cancelAnimationFrame(raf);
    }
    const timer = window.setTimeout(() => setBelowFoldReady(true), 1400);
    return () => window.clearTimeout(timer);
  }, [backdropReady, belowFoldReady]);

  // Parallel background stream resolve + initial video segment warmup (starts 180ms after logo kick-off).
  useEffect(() => {
    router.prefetch(`/watch/${title.id}`);
    const timer = window.setTimeout(() => {
      prefetchPlaybackPlan({
        id: title.id,
        title: title.title,
        year: title.year,
        isSeries,
        season: 1,
        episode: 1,
      });
    }, 180);
    return () => window.clearTimeout(timer);
  }, [router, title.id, title.title, title.year, isSeries]);

  useEffect(() => {
    if (!trailerKey || prefersReducedMotion()) return;
    const timer = window.setTimeout(() => setShowTrailer(true), 3000);
    return () => window.clearTimeout(timer);
  }, [trailerKey]);

  const sendTrailerCommand = (func: string) => {
    iframeRef.current?.contentWindow?.postMessage(
      JSON.stringify({ event: "command", func, args: [] }),
      "*",
    );
  };

  const toggleMute = () => {
    const nextMuted = !muted;
    setMuted(nextMuted);
    sendTrailerCommand(nextMuted ? "mute" : "unMute");
  };

  const toggleTrailerPlayback = () => {
    if (!showTrailer || !trailerReady) return;
    const nextPaused = !trailerPaused;
    setTrailerPaused(nextPaused);
    sendTrailerCommand(nextPaused ? "pauseVideo" : "playVideo");
  };

  const handleHeroClick = (event: React.MouseEvent<HTMLElement>) => {
    if (!showTrailer || !trailerReady) return;
    const target = event.target as HTMLElement;
    if (target.closest("a, button")) return;
    toggleTrailerPlayback();
  };

  useGSAP(() => {
    if (!scene.current || prefersReducedMotion()) return;

    const image = scene.current.querySelector<HTMLElement>("[data-scene-img]");
    const cursorLayer = scene.current.querySelector<HTMLElement>("[data-scene-cursor]");

    if (image) {
      gsap.fromTo(
        image,
        { scale: 1.025, xPercent: -0.6, yPercent: -0.4 },
        {
          scale: 1.065,
          xPercent: 0.7,
          yPercent: 0.5,
          duration: 22,
          ease: "sine.inOut",
          repeat: -1,
          yoyo: true,
        },
      );
    }

    if (cursorLayer && window.matchMedia("(hover: hover) and (pointer: fine)").matches) {
      gsap.set(cursorLayer, { scale: 1.035 });
      const moveX = gsap.quickTo(cursorLayer, "x", { duration: 1.5, ease: "power2.out" });
      const moveY = gsap.quickTo(cursorLayer, "y", { duration: 1.5, ease: "power2.out" });

      const onMove = (event: globalThis.PointerEvent) => {
        const nx = event.clientX / window.innerWidth - 0.5;
        const ny = event.clientY / window.innerHeight - 0.5;
        moveX(-nx * 18);
        moveY(-ny * 10);
      };

      const onLeave = () => {
        moveX(0);
        moveY(0);
      };

      window.addEventListener("pointermove", onMove, { passive: true });
      document.addEventListener("pointerleave", onLeave);
      return () => {
        window.removeEventListener("pointermove", onMove);
        document.removeEventListener("pointerleave", onLeave);
      };
    }
  }, { scope: scene, dependencies: [title.id, logoReady] });

  useGSAP(() => {
    if (prefersReducedMotion() || isOpeningFilm()) return;
    const backdrop = scene.current?.querySelector("[data-scene-backdrop]");
    const logo = scene.current?.querySelector("[data-scene-logo]");
    const elements = scene.current?.querySelectorAll("[data-scene-reveal]");
    const tl = gsap.timeline({ defaults: { ease: motionEase } });

    if (backdrop) {
      tl.fromTo(
        backdrop,
        { opacity: 0.12, scale: 1.05 },
        { opacity: 1, scale: 1, duration: 1.2, clearProps: "opacity,transform" },
        0,
      );
    }
    if (logo) {
      tl.fromTo(
        logo,
        { opacity: 0, y: 18, scale: 0.96, filter: "blur(8px)" },
        { opacity: 1, y: 0, scale: 1, filter: "blur(0px)", duration: 0.95, clearProps: "opacity,transform,filter" },
        0.1,
      );
    }
    if (elements?.length) {
      tl.fromTo(
        elements,
        { opacity: 0, y: 14 },
        {
          opacity: 1,
          y: 0,
          duration: 0.78,
          stagger: 0.06,
          clearProps: "opacity,transform",
        },
        0.18,
      );
    }
  }, { scope: scene, dependencies: [title.id], revertOnUpdate: true });

  const trailerSrc = trailerKey
    ? `https://www.youtube-nocookie.com/embed/${trailerKey}?enablejsapi=1&autoplay=1&mute=1&controls=0&disablekb=1&fs=0&modestbranding=1&rel=0&playsinline=1&iv_load_policy=3`
    : "";

  const rating = title.voteAverage && title.voteAverage > 0 ? title.voteAverage.toFixed(1) : null;
  const metaParts = [
    title.year > 0 ? String(title.year) : "",
    title.duration ?? "",
    title.genres.slice(0, 3).join(", "),
  ].filter(Boolean);

  const rawHeroSrc =
    title.images?.heroOriginal ||
    title.images?.hero ||
    title.backdrop ||
    title.artwork ||
    title.images?.poster ||
    title.poster ||
    "";
  const heroSrc = adaptTMDBImage(rawHeroSrc, "hero", slowNet);

  return (
    <div ref={scene}>
      <section
        className={`${styles.hero} ${showTrailer && trailerReady ? styles.heroInteractive : ""}`}
        onClick={handleHeroClick}
      >
        <div className={styles.backdrop} data-scene-backdrop>
          {heroSrc && logoReady && (
            <div className={styles.backdropCursor} data-scene-cursor>
              <Image
                src={heroSrc}
                alt=""
                fill
                priority
                fetchPriority="high"
                decoding="async"
                unoptimized
                sizes="100vw"
                style={{ objectPosition: title.artworkPosition }}
                className={`${styles.heroImg} ${backdropReady ? styles.heroImgReady : styles.heroImgPending}`}
                data-scene-img
                onLoad={() => setBackdropReady(true)}
                ref={(el) => {
                  if (el?.complete && el.naturalWidth > 0 && !backdropReady) {
                    window.requestAnimationFrame(() => setBackdropReady(true));
                  }
                }}
              />
            </div>
          )}
          {showTrailer && trailerSrc && (
            <div className={`${styles.trailerLayer} ${trailerReady ? styles.trailerVisible : ""}`} aria-hidden="true">
              <iframe
                ref={iframeRef}
                src={trailerSrc}
                title={`${title.title} trailer preview`}
                allow="autoplay; encrypted-media"
                onLoad={() => window.setTimeout(() => setTrailerReady(true), 1400)}
              />
            </div>
          )}
        </div>
        <div className={styles.shade} aria-hidden="true" />

        <div className={styles.inner}>
          <div className={styles.top}>
            {backHref && backLabel && (
              <Link href={backHref} className={styles.back} data-film-reveal="back">
                <ArrowLeft size={15} strokeWidth={1.8} aria-hidden />
                <span>{backLabel}</span>
              </Link>
            )}
          </div>

          <div className={styles.heroRow}>
            <div className={styles.content}>
              <div className={styles.logoWrap} data-scene-logo>
                <TitleLogo title={title} className={styles.logo} priority onReady={handleLogoReady} />
              </div>

              <div className={styles.meta} data-scene-reveal data-film-reveal="genres">
                {rating && (
                  <span className={styles.rating}>
                    <Star size={12} fill="currentColor" strokeWidth={0} aria-hidden />
                    {rating}
                  </span>
                )}
                {certification && <span className={styles.cert}>{certification}</span>}
                {metaParts.map((part, index) => (
                  <span key={part}>
                    {(index > 0 || rating || certification) && <span className={styles.metaDot} aria-hidden>·</span>}
                    {part}
                  </span>
                ))}
              </div>

              {title.synopsis && (
                <p className={styles.synopsis} data-scene-reveal data-film-reveal="copy">
                  {title.synopsis}
                </p>
              )}

              <div className={styles.actions}>
                <div
                  data-scene-reveal
                  data-film-reveal="play"
                  onPointerEnter={() => prefetchPlaybackPlan({
                    id: title.id,
                    title: title.title,
                    year: title.year,
                    isSeries,
                    season: 1,
                    episode: 1,
                  }, true)}
                >
                  {playControl}
                </div>
                <div className={styles.watchlist} data-scene-reveal data-film-reveal="watchlist">
                  <WatchlistButton titleId={title.id} />
                </div>
                {status && <span className={styles.status} data-scene-reveal>{status}</span>}
              </div>
            </div>

            {showTrailer && trailerReady && (
              <div className={styles.trailerControls}>
                <button
                  type="button"
                  className={styles.muteBtn}
                  onClick={toggleTrailerPlayback}
                  aria-label={trailerPaused ? "Play trailer preview" : "Pause trailer preview"}
                  title={trailerPaused ? "Play trailer" : "Pause trailer"}
                >
                  {trailerPaused ? <Play size={16} fill="currentColor" aria-hidden /> : <Pause size={16} fill="currentColor" aria-hidden />}
                </button>
                <button
                  type="button"
                  className={styles.muteBtn}
                  onClick={toggleMute}
                  aria-label={muted ? "Unmute trailer" : "Mute trailer"}
                  title={muted ? "Unmute trailer" : "Mute trailer"}
                >
                  {muted ? <VolumeX size={18} strokeWidth={1.8} aria-hidden /> : <Volume2 size={18} strokeWidth={1.8} aria-hidden />}
                </button>
              </div>
            )}
          </div>
        </div>
      </section>

      {belowFoldReady && afterHero && (
        <div className={styles.afterHeroSlot} data-scene-reveal>
          {afterHero}
        </div>
      )}

      {belowFoldReady && related.length > 0 && (
        <section className={styles.related} aria-label="More to explore" data-scene-reveal>
          <div className={styles.relatedHeading} data-film-reveal="related">
            <h2>More to explore</h2>
            <span aria-hidden="true" />
          </div>
          <div className={styles.cards} data-lenis-prevent-horizontal data-film-reveal-cards>
            {related.map((item) => (
              <div key={item.id} className={styles.cardSlot}>
                <MediaCard title={item} variant="poster" />
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
