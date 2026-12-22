"use client";

/* eslint-disable @next/next/no-img-element */

import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import Image from "next/image";
import { ChevronLeft, ChevronRight, Globe2, Play, RefreshCw, Search } from "lucide-react";
import type { MediaTitle } from "@/features/catalog/types";
import { getApiBase } from "@/features/catalog/api";
import { useScrollFade } from "@/components/motion/use-scroll-fade";
import { SegmentLoader } from "@/components/ui/segment-loader";
import { CustomPlayer } from "@/features/player/custom-player";
import type { PlaybackPlan } from "@/features/player/types";
import styles from "./sports-view.module.css";

interface SportsEvent {
  id: string;
  category: string;
  event: string;
  homeTeam?: string;
  awayTeam?: string;
  homeLogo?: string;
  awayLogo?: string;
  time?: string;
  tournament?: string;
  country?: string;
  status?: string;
  source?: string;
  resolvable?: boolean;
  streams?: string[];
  poster?: string;
  background?: string;
}

interface SportsCategory {
  name: string;
  count: number;
}

interface SportsChannel {
  id: string;
  name: string;
  country?: string;
  languages?: string[];
  streams: string[];
  source?: string;
  resolvable?: boolean;
  poster?: string;
}

interface SportsResponse {
  events: SportsEvent[];
  categories: SportsCategory[];
  channels: SportsChannel[];
  updatedAt?: string;
  warnings?: string[];
}

const CHANNEL_STEP = 20;
const FIXTURE_STEP = 12;
const HERO_SLIDE_MS = 7000;

// Curated ordering for the "Top sports channels" shelf so recognizable
// networks lead the rail while the full catalog stays accessible below.
const TOP_CHANNEL_HINTS = [
  "sky sports",
  "sky sport",
  "espn",
  "fox sports",
  "dazn",
  "eurosport",
  "tnt sports",
  "bein",
  "star sports",
  "willow",
  "nba tv",
  "nfl network",
  "f1",
  "motogp",
  "cricket",
  "wwe",
  "tennis",
  "golf",
];

function TeamCrest({ src }: { src?: string }) {
  const [failed, setFailed] = useState(false);
  if (!src || failed) return null;
  return (
    <Image
      src={src}
      alt=""
      width={18}
      height={18}
      unoptimized
      loading="lazy"
      className={styles.crest}
      onError={() => setFailed(true)}
    />
  );
}

function liveSportsTitle(id: string, name: string): MediaTitle {
  return {
    id: `sports-${id}`,
    title: name,
    kind: "movie",
    year: 0,
    genres: ["Live Sports"],
    synopsis: "",
    artwork: "",
  };
}

function liveSportsPlan(id: string, name: string, streams: string[]): PlaybackPlan {
  return {
    titleId: `sports-${id}`,
    mode: "live",
    sources: streams.map((url, index) => ({
      id: `sports-${id}-${index}`,
      label: `${name} · Live`,
      type: "hls" as const,
      url,
      quality: "Live",
    })),
    skipSegments: [],
  };
}

function channelInitials(name: string): string {
  const words = name.replace(/[^A-Za-z0-9 ]/g, " ").split(/\s+/).filter(Boolean);
  if (words.length === 0) return "TV";
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
  return `${words[0][0]}${words[1][0]}`.toUpperCase();
}

function ChannelCard({
  channel,
  opening,
  disabled,
  onOpen,
}: {
  channel: SportsChannel;
  opening: boolean;
  disabled: boolean;
  onOpen: () => void;
}) {
  const [imageFailed, setImageFailed] = useState(false);
  const showImage = Boolean(channel.poster) && !imageFailed;
  const meta = opening
    ? "Finding live stream…"
    : [
        channel.country ? channel.country.toUpperCase() : "",
        channel.languages && channel.languages.length > 0 ? channel.languages.slice(0, 2).join(", ") : "",
      ].filter(Boolean).join(" · ") || (channel.source === "nuvio" ? "24/7 sports network" : "Live sports channel");
  return (
    <button
      type="button"
      className={styles.channelCard}
      disabled={disabled}
      aria-busy={opening || undefined}
      onClick={onOpen}
    >
      <span className={styles.channelThumb}>
        {showImage ? (
          <img
            src={channel.poster}
            alt=""
            loading="lazy"
            className={styles.channelImg}
            onError={() => setImageFailed(true)}
          />
        ) : (
          <span className={styles.channelFallback} aria-hidden>
            {channelInitials(channel.name)}
          </span>
        )}
        <span className={styles.channelShade} aria-hidden />
        <span className={styles.liveTag}>
          <span className={styles.liveDot} aria-hidden />
          LIVE
        </span>
        <span className={styles.channelHover} aria-hidden>
          {opening ? <span className={styles.spinner} /> : <Play size={17} fill="currentColor" />}
        </span>
      </span>
      <span className={styles.channelCardMeta}>
        <strong>{channel.name}</strong>
        <em>{meta}</em>
      </span>
    </button>
  );
}

function EventPosterCard({
  event,
  opening,
  disabled,
  onOpen,
}: {
  event: SportsEvent;
  opening: boolean;
  disabled: boolean;
  onOpen: () => void;
}) {
  const [imageFailed, setImageFailed] = useState(false);
  const art = event.background || event.poster;
  const showImage = Boolean(art) && !imageFailed;
  const live = (event.status ?? "").toLowerCase() === "live";
  const meta = [event.category, event.tournament].filter(Boolean).join(" · ");
  const status = live ? "LIVE" : event.time || "UPCOMING";
  return (
    <button
      type="button"
      className={styles.eventCard}
      disabled={disabled}
      aria-busy={opening || undefined}
      onClick={onOpen}
    >
      <span className={styles.eventArt}>
        {showImage ? (
          <img
            src={art}
            alt=""
            loading="lazy"
            className={styles.eventImg}
            onError={() => setImageFailed(true)}
          />
        ) : (
          <span className={styles.eventFallback} aria-hidden>
            <span className={styles.eventFallbackCat}>{event.category || "Live Sports"}</span>
            <span className={styles.eventFallbackTitle}>{event.event}</span>
          </span>
        )}
        <span className={styles.eventShade} aria-hidden />
        <span className={styles.eventBadgeRow}>
          <span className={styles.eventCatBadge}>{event.category || "Live"}</span>
          <span className={`${styles.eventStatusBadge} ${live ? styles.eventLive : ""}`}>
            {live && <span className={styles.liveDot} aria-hidden />}
            {status}
          </span>
        </span>
        <span className={styles.eventHover}>
          <span className={styles.eventPlayCircle} aria-hidden>
            {opening ? <span className={styles.spinner} /> : <Play size={18} fill="currentColor" />}
          </span>
          <span>{opening ? "Finding stream…" : "Watch live"}</span>
        </span>
      </span>
      <span className={styles.eventBody}>
        <strong>{event.event}</strong>
        <em>{meta || "Live sports stream"}</em>
      </span>
    </button>
  );
}

function Rail({ children, label }: { children: ReactNode; label: string }) {
  const railRef = useRef<HTMLDivElement>(null);
  const { canLeft, canRight, maskStyle } = useScrollFade(railRef);
  const scrollRail = (direction: number) => {
    railRef.current?.scrollBy({
      left: direction * Math.max(320, railRef.current.clientWidth * 0.72),
      behavior: "smooth",
    });
  };
  return (
    <div className={styles.railWrap}>
      {canLeft && (
        <button
          type="button"
          className={`${styles.railBtn} ${styles.railPrev}`}
          aria-label={`Scroll ${label} left`}
          onClick={() => scrollRail(-1)}
        >
          <ChevronLeft size={20} strokeWidth={1.8} aria-hidden />
        </button>
      )}
      <div className={styles.rail} style={maskStyle} data-lenis-prevent-horizontal ref={railRef}>
        {children}
      </div>
      {canRight && (
        <button
          type="button"
          className={`${styles.railBtn} ${styles.railNext}`}
          aria-label={`Scroll ${label} right`}
          onClick={() => scrollRail(1)}
        >
          <ChevronRight size={20} strokeWidth={1.8} aria-hidden />
        </button>
      )}
    </div>
  );
}

function ChannelRail({
  heading,
  channels,
  openingId,
  onOpen,
}: {
  heading: string;
  channels: SportsChannel[];
  openingId: string | null;
  onOpen: (channel: SportsChannel) => void;
}) {
  if (channels.length === 0) return null;
  return (
    <section className={styles.shelf} aria-label={heading}>
      <div className={styles.shelfHead}>
        <div className={styles.shelfTitle}>
          <h2>{heading}</h2>
          <span className={styles.count}>{channels.length}</span>
          <span className={styles.rule} aria-hidden />
        </div>
      </div>
      <Rail label={heading}>
        {channels.map((channel) => (
          <ChannelCard
            key={channel.id}
            channel={channel}
            opening={openingId === channel.id}
            disabled={openingId !== null}
            onOpen={() => onOpen(channel)}
          />
        ))}
      </Rail>
    </section>
  );
}

export function SportsView() {
  const [data, setData] = useState<SportsResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const [query, setQuery] = useState("");
  const [countryFilter, setCountryFilter] = useState("all");
  const [categoryFilter, setCategoryFilter] = useState("all");
  const [channelLimit, setChannelLimit] = useState(CHANNEL_STEP);
  const [fixtureLimit, setFixtureLimit] = useState(FIXTURE_STEP);
  const [heroIndex, setHeroIndex] = useState(0);
  const [heroPaused, setHeroPaused] = useState(false);
  const [activePlayback, setActivePlayback] = useState<{
    key: string;
    title: MediaTitle;
    plan: PlaybackPlan;
  } | null>(null);
  const [openingId, setOpeningId] = useState<string | null>(null);
  const [openError, setOpenError] = useState<string | null>(null);

  useEffect(() => {
    const controller = new AbortController();
    let mounted = true;

    const load = async () => {
      try {
        const response = await fetch(`${getApiBase()}/api/sports`, {
          cache: "no-store",
          signal: controller.signal,
        });
        if (!response.ok) throw new Error(`HTTP ${response.status}`);
        const payload = (await response.json()) as SportsResponse;
        if (mounted) {
          setData(payload);
          setError(null);
        }
      } catch (err) {
        if (!mounted || controller.signal.aborted) return;
        setError(err instanceof Error ? err.message : "Unable to load sports feeds");
      } finally {
        if (mounted) setLoading(false);
      }
    };

    void load();
    return () => {
      mounted = false;
      controller.abort();
    };
  }, [reloadKey]);

  const channels = data?.channels ?? [];
  const events = data?.events ?? [];

  const playableEvents = useMemo(
    () => events.filter((event) => event.resolvable === true || (event.streams?.length ?? 0) > 0),
    [events],
  );
  const fixtures = useMemo(
    () => events.filter((event) => event.resolvable !== true && (event.streams?.length ?? 0) === 0),
    [events],
  );

  const heroEvents = useMemo(() => {
    const withArt = playableEvents.filter((event) => Boolean(event.background || event.poster));
    return (withArt.length > 0 ? withArt : playableEvents).slice(0, 8);
  }, [playableEvents]);

  useEffect(() => {
    if (heroPaused || heroEvents.length <= 1) return;
    const timer = window.setInterval(() => {
      setHeroIndex((index) => (index + 1) % heroEvents.length);
    }, HERO_SLIDE_MS);
    return () => window.clearInterval(timer);
  }, [heroPaused, heroEvents.length]);

  const activeHeroIndex = heroEvents.length > 0 ? Math.min(heroIndex, heroEvents.length - 1) : 0;
  const activeHero = heroEvents[activeHeroIndex] ?? null;

  // Channels with artwork first so the directory opens with rich cards, then
  // the rest alphabetically (stable for search/filter).
  const allChannels = useMemo(
    () =>
      [...channels].sort((a, b) => {
        const artDiff = Number(Boolean(b.poster)) - Number(Boolean(a.poster));
        if (artDiff !== 0) return artDiff;
        return a.name.localeCompare(b.name);
      }),
    [channels],
  );

  const topChannels = useMemo(() => {
    const nuvio = channels.filter((channel) => channel.source === "nuvio" && channel.poster);
    const pool = nuvio.length > 0 ? nuvio : channels.filter((channel) => channel.poster).slice(0, 24);
    const rank = (name: string) => {
      const lower = name.toLowerCase();
      const index = TOP_CHANNEL_HINTS.findIndex((hint) => lower.includes(hint));
      return index === -1 ? TOP_CHANNEL_HINTS.length : index;
    };
    return [...pool]
      .sort((a, b) => rank(a.name) - rank(b.name) || a.name.localeCompare(b.name))
      .slice(0, 28);
  }, [channels]);

  const indianChannels = useMemo(() => {
    const matcher = /(star sports|star sport|sony sports|sony ten|ten sports|dd sports|sports18|jiohotstar|hotstar|willow cricket|kabaddi|cricket)/i;
    return channels
      .filter((channel) => (channel.country ?? "").toLowerCase() === "in" || matcher.test(channel.name))
      .sort((a, b) => Number(Boolean(b.poster)) - Number(Boolean(a.poster)) || a.name.localeCompare(b.name))
      .slice(0, 32);
  }, [channels]);

  const f1Channels = useMemo(() => {
    const matcher = /(\bf1\b|formula\s*1|formula1|motogp|motorsport|racing|grand prix)/i;
    return channels
      .filter((channel) => matcher.test(channel.name))
      .sort((a, b) => Number(Boolean(b.poster)) - Number(Boolean(a.poster)) || a.name.localeCompare(b.name))
      .slice(0, 24);
  }, [channels]);

  const indianEvents = useMemo(() => {
    const matcher = /(\bindia(n)?\b|cricket|kabaddi|ipl\b)/i;
    return playableEvents.filter((event) => matcher.test(`${event.category} ${event.tournament} ${event.event}`));
  }, [playableEvents]);

  const f1Events = useMemo(() => {
    const matcher = /(\bf1\b|formula\s*1|formula1|motogp|motorsport|racing|grand prix|nascar|indycar|rally|speedway)/i;
    return playableEvents.filter((event) => matcher.test(`${event.category} ${event.tournament} ${event.event}`));
  }, [playableEvents]);

  const countries = useMemo(() => {
    const set = new Set<string>();
    for (const channel of channels) {
      if (channel.country) set.add(channel.country.toLowerCase());
    }
    return Array.from(set).sort();
  }, [channels]);

  const categories = useMemo(() => {
    const map = new Map<string, number>();
    for (const category of data?.categories ?? []) map.set(category.name, category.count);
    if (map.size === 0 || fixtures.length > 0) {
      const fixtureCounts = new Map<string, number>();
      for (const event of fixtures) {
        const name = event.category || "Other";
        fixtureCounts.set(name, (fixtureCounts.get(name) ?? 0) + 1);
      }
      if (fixtureCounts.size > 0) map.clear();
      for (const [name, count] of fixtureCounts) map.set(name, count);
    }
    return Array.from(map.entries())
      .map(([name, count]) => ({ name, count }))
      .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
  }, [data?.categories, fixtures]);

  const filteredChannels = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return allChannels.filter((channel) => {
      if (countryFilter !== "all" && (channel.country ?? "").toLowerCase() !== countryFilter) return false;
      if (!needle) return true;
      return (
        channel.name.toLowerCase().includes(needle) ||
        (channel.country ?? "").toLowerCase().includes(needle) ||
        (channel.languages ?? []).some((lang) => lang.toLowerCase().includes(needle))
      );
    });
  }, [allChannels, countryFilter, query]);

  const filteredFixtures = useMemo(() => {
    return fixtures.filter((event) => categoryFilter === "all" || event.category === categoryFilter);
  }, [fixtures, categoryFilter]);

  const fetchLiveStreams = async (id: string): Promise<string[]> => {
    const response = await fetch(`${getApiBase()}/api/sports/streams?id=${encodeURIComponent(id)}`, {
      cache: "no-store",
    });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const payload = (await response.json()) as { streams?: string[] };
    return Array.isArray(payload.streams) ? payload.streams : [];
  };

  const openChannel = (channel: SportsChannel) => {
    void openLiveSports({
      id: channel.id,
      name: channel.name,
      streams: channel.streams,
      resolvable: channel.resolvable,
    });
  };

  const openLiveSports = async (input: {
    id: string;
    name: string;
    streams?: string[];
    resolvable?: boolean;
  }) => {
    if (openingId) return;
    setOpenError(null);
    let streams = input.streams ?? [];
    if (streams.length === 0 && input.resolvable) {
      setOpeningId(input.id);
      try {
        streams = await fetchLiveStreams(input.id);
      } catch {
        setOpeningId(null);
        setOpenError(`Could not load a live stream for ${input.name}. Try another live event.`);
        return;
      }
      setOpeningId(null);
    }
    if (streams.length === 0) {
      setOpenError(`No live stream is available for ${input.name} right now.`);
      return;
    }
    setActivePlayback({
      key: `sports-${input.id}`,
      title: liveSportsTitle(input.id, input.name),
      plan: liveSportsPlan(input.id, input.name, streams),
    });
  };

  if (activePlayback) {
    return (
      <CustomPlayer
        key={activePlayback.key}
        title={activePlayback.title}
        plan={activePlayback.plan}
        backHref="/sports"
        onBack={() => setActivePlayback(null)}
      />
    );
  }

  if (loading && !data) {
    return (
      <main className={`page-shell ${styles.page}`}>
        <div className={styles.state}>
          <SegmentLoader size="md" label="Loading sports" />
          <p>Loading live sports…</p>
        </div>
      </main>
    );
  }

  if (error && !data) {
    return (
      <main className={`page-shell ${styles.page}`}>
        <div className={styles.state}>
          <p>{error}</p>
          <button
            type="button"
            className={styles.actionBtn}
            onClick={() => {
              setLoading(true);
              setReloadKey((key) => key + 1);
            }}
          >
            Try again
          </button>
        </div>
      </main>
    );
  }

  const heroArt = activeHero ? activeHero.background || activeHero.poster : undefined;
  const heroMetaText = activeHero
    ? [
        activeHero.tournament,
        activeHero.country,
        activeHero.homeTeam && activeHero.awayTeam ? `${activeHero.homeTeam} vs ${activeHero.awayTeam}` : "",
      ]
        .filter(Boolean)
        .join(" · ") || "Live event"
    : "Live events, 24/7 sports channels and today's fixtures";

  return (
    <main className={styles.page}>
      <section
        className={styles.hero}
        aria-label="Featured live sports"
        onMouseEnter={() => setHeroPaused(true)}
        onMouseLeave={() => setHeroPaused(false)}
      >
        {heroArt && <img className={styles.heroBackdrop} src={heroArt} alt="" aria-hidden />}
        <div className={styles.heroShade} aria-hidden />

        <button
          type="button"
          className={styles.heroRefresh}
          onClick={() => {
            setLoading(true);
            setReloadKey((key) => key + 1);
          }}
          disabled={loading}
          aria-label="Refresh sports feeds"
          title="Refresh sports"
        >
          <RefreshCw size={15} strokeWidth={1.9} aria-hidden className={loading ? styles.spinning : undefined} />
        </button>

        <div className={styles.heroLayout}>
          <div className={styles.heroCopy} key={activeHero?.id ?? "fallback"}>
            <div className={styles.heroEyebrow}>
              <span className={styles.heroLivePill}>
                <span className={styles.liveDot} aria-hidden />
                LIVE SPORTS
              </span>
              {activeHero?.category && <span className={styles.heroCat}>{activeHero.category}</span>}
              {data && (
                <span className={styles.heroSummary}>
                  {playableEvents.length} live · {data.channels.length} channels
                </span>
              )}
            </div>

            <h1>{activeHero?.event ?? "Live sports, all in one place"}</h1>
            <p className={styles.heroMeta}>{heroMetaText}</p>

            <div className={styles.heroActions}>
              {activeHero && (
                <button
                  type="button"
                  className={styles.heroWatch}
                  disabled={openingId !== null}
                  onClick={() =>
                    void openLiveSports({
                      id: activeHero.id,
                      name: activeHero.event,
                      streams: activeHero.streams,
                      resolvable: activeHero.resolvable,
                    })
                  }
                >
                  {openingId === activeHero.id ? (
                    <span className={styles.spinner} aria-hidden />
                  ) : (
                    <Play size={17} fill="currentColor" aria-hidden />
                  )}
                  {openingId === activeHero.id ? "Finding stream…" : "Watch live"}
                </button>
              )}
              {heroEvents.length > 1 && (
                <div className={styles.heroNav}>
                  <button
                    type="button"
                    className={styles.heroArrow}
                    aria-label="Previous live event"
                    onClick={() => setHeroIndex((activeHeroIndex - 1 + heroEvents.length) % heroEvents.length)}
                  >
                    <ChevronLeft size={17} strokeWidth={2} aria-hidden />
                  </button>
                  <div className={styles.heroDots}>
                    {heroEvents.map((event, index) => (
                      <button
                        key={event.id}
                        type="button"
                        className={`${styles.heroDot} ${index === activeHeroIndex ? styles.heroDotActive : ""}`}
                        aria-label={`Show ${event.event}`}
                        aria-current={index === activeHeroIndex}
                        onClick={() => setHeroIndex(index)}
                      />
                    ))}
                  </div>
                  <button
                    type="button"
                    className={styles.heroArrow}
                    aria-label="Next live event"
                    onClick={() => setHeroIndex((activeHeroIndex + 1) % heroEvents.length)}
                  >
                    <ChevronRight size={17} strokeWidth={2} aria-hidden />
                  </button>
                </div>
              )}
            </div>
          </div>

          {activeHero && heroArt && (
            <div className={styles.heroArt} key={activeHero.id}>
              <img src={heroArt} alt="" className={styles.heroArtImg} />
            </div>
          )}
        </div>
      </section>

      <div className={`browse-shell ${styles.browse}`}>
        {openError && (
          <p className={styles.openError} role="status">
            {openError}
          </p>
        )}

        {playableEvents.length > 0 && (
          <section className={styles.shelf} aria-label="Live now">
            <div className={styles.shelfHead}>
              <div className={styles.shelfTitle}>
                <h2>Live now</h2>
                <span className={styles.count}>{playableEvents.length}</span>
                <span className={styles.rule} aria-hidden />
              </div>
            </div>
            <Rail label="Live now">
              {playableEvents.map((event) => (
                <EventPosterCard
                  key={event.id}
                  event={event}
                  opening={openingId === event.id}
                  disabled={openingId !== null}
                  onOpen={() =>
                    void openLiveSports({
                      id: event.id,
                      name: event.event,
                      streams: event.streams,
                      resolvable: event.resolvable,
                    })
                  }
                />
              ))}
            </Rail>
          </section>
        )}

        <ChannelRail heading="Top sports" channels={topChannels} openingId={openingId} onOpen={openChannel} />

        {(indianChannels.length > 0 || indianEvents.length > 0) && (
          <section className={styles.shelf} aria-label="Indian sports">
            <div className={styles.shelfHead}>
              <div className={styles.shelfTitle}>
                <h2>Indian sports</h2>
                <span className={styles.count}>{indianEvents.length + indianChannels.length}</span>
                <span className={styles.rule} aria-hidden />
              </div>
            </div>
            <Rail label="Indian sports">
              {indianEvents.map((event) => (
                <EventPosterCard
                  key={event.id}
                  event={event}
                  opening={openingId === event.id}
                  disabled={openingId !== null}
                  onOpen={() =>
                    void openLiveSports({
                      id: event.id,
                      name: event.event,
                      streams: event.streams,
                      resolvable: event.resolvable,
                    })
                  }
                />
              ))}
              {indianChannels.map((channel) => (
                <ChannelCard
                  key={channel.id}
                  channel={channel}
                  opening={openingId === channel.id}
                  disabled={openingId !== null}
                  onOpen={() => openChannel(channel)}
                />
              ))}
            </Rail>
          </section>
        )}

        {(f1Channels.length > 0 || f1Events.length > 0) && (
          <section className={styles.shelf} aria-label="F1 and motorsport">
            <div className={styles.shelfHead}>
              <div className={styles.shelfTitle}>
                <h2>F1 &amp; motorsport</h2>
                <span className={styles.count}>{f1Events.length + f1Channels.length}</span>
                <span className={styles.rule} aria-hidden />
              </div>
            </div>
            <Rail label="F1 and motorsport">
              {f1Events.map((event) => (
                <EventPosterCard
                  key={event.id}
                  event={event}
                  opening={openingId === event.id}
                  disabled={openingId !== null}
                  onOpen={() =>
                    void openLiveSports({
                      id: event.id,
                      name: event.event,
                      streams: event.streams,
                      resolvable: event.resolvable,
                    })
                  }
                />
              ))}
              {f1Channels.map((channel) => (
                <ChannelCard
                  key={channel.id}
                  channel={channel}
                  opening={openingId === channel.id}
                  disabled={openingId !== null}
                  onOpen={() => openChannel(channel)}
                />
              ))}
            </Rail>
          </section>
        )}

        <section className={styles.section} aria-label="All sports channels">
          <div className={styles.toolbar}>
            <div className={styles.toolbarHeading}>
              <h2>All sports channels</h2>
              <span className={styles.count}>{filteredChannels.length}</span>
              <span className={styles.rule} aria-hidden />
            </div>
            <div className={styles.filters}>
              <label className={styles.searchField}>
                <Search size={15} strokeWidth={1.8} aria-hidden />
                <input
                  type="search"
                  placeholder="Search channels"
                  value={query}
                  onChange={(event) => {
                    setQuery(event.target.value);
                    setChannelLimit(CHANNEL_STEP);
                  }}
                />
              </label>
              <label className={styles.selectField}>
                <Globe2 size={14} strokeWidth={1.8} aria-hidden />
                <select
                  value={countryFilter}
                  onChange={(event) => {
                    setCountryFilter(event.target.value);
                    setChannelLimit(CHANNEL_STEP);
                  }}
                  aria-label="Filter channels by country"
                >
                  <option value="all">All regions</option>
                  {countries.map((country) => (
                    <option key={country} value={country}>
                      {country.toUpperCase()}
                    </option>
                  ))}
                </select>
              </label>
            </div>
          </div>

          {filteredChannels.length === 0 ? (
            <p className={styles.empty}>No channels match this filter.</p>
          ) : (
            <>
              <div className={styles.channelGrid}>
                {filteredChannels.slice(0, channelLimit).map((channel) => (
                  <ChannelCard
                    key={channel.id}
                    channel={channel}
                    opening={openingId === channel.id}
                    disabled={openingId !== null}
                    onOpen={() =>
                      void openLiveSports({
                        id: channel.id,
                        name: channel.name,
                        streams: channel.streams,
                        resolvable: channel.resolvable,
                      })
                    }
                  />
                ))}
              </div>
              {channelLimit < filteredChannels.length && (
                <div className={styles.moreRow}>
                  <button
                    type="button"
                    className={styles.actionBtn}
                    onClick={() => setChannelLimit((limit) => limit + CHANNEL_STEP)}
                  >
                    Load more ({filteredChannels.length - channelLimit} remaining)
                  </button>
                </div>
              )}
            </>
          )}
        </section>

        {fixtures.length > 0 && (
          <section className={styles.section} aria-label="Fixtures">
            <div className={styles.toolbarHeading}>
              <h2>Fixtures</h2>
              <span className={styles.count}>{filteredFixtures.length}</span>
              <span className={styles.rule} aria-hidden />
            </div>

            <div className={styles.categoryBar} role="tablist" aria-label="Filter fixtures by sport" data-lenis-prevent-horizontal>
              <button
                type="button"
                role="tab"
                aria-selected={categoryFilter === "all"}
                className={`${styles.catBtn} ${categoryFilter === "all" ? styles.catActive : ""}`}
                onClick={() => {
                  setCategoryFilter("all");
                  setFixtureLimit(FIXTURE_STEP);
                }}
              >
                All
              </button>
              {categories.map((category) => (
                <button
                  key={category.name}
                  type="button"
                  role="tab"
                  aria-selected={categoryFilter === category.name}
                  className={`${styles.catBtn} ${categoryFilter === category.name ? styles.catActive : ""}`}
                  onClick={() => {
                    setCategoryFilter(category.name);
                    setFixtureLimit(FIXTURE_STEP);
                  }}
                >
                  {category.name}
                </button>
              ))}
            </div>

            {filteredFixtures.length === 0 ? (
              <p className={styles.empty}>No fixtures right now for this sport.</p>
            ) : (
              <>
                <div className={styles.fixtureGrid}>
                  {filteredFixtures.slice(0, fixtureLimit).map((event) => {
                    const live = (event.status ?? "").toLowerCase() === "live";
                    const statusLabel = live
                      ? "LIVE"
                      : !event.status || event.status === "NS"
                        ? event.time || "Scheduled"
                        : event.status;
                    return (
                      <article key={event.id} className={styles.fixtureCard}>
                        <div className={styles.fixtureTop}>
                          <span className={styles.fixtureCategory}>{event.category}</span>
                          <span className={`${styles.fixtureStatus} ${live ? styles.isLive : ""}`}>
                            {live && <span className={styles.liveDot} aria-hidden />}
                            {statusLabel}
                          </span>
                        </div>

                        <h3>{event.event}</h3>

                        {(event.homeTeam || event.awayTeam) && (
                          <div className={styles.teams}>
                            <TeamCrest src={event.homeLogo} />
                            <span>{event.homeTeam || "TBD"}</span>
                            <em>vs</em>
                            <span>{event.awayTeam || "TBD"}</span>
                            <TeamCrest src={event.awayLogo} />
                          </div>
                        )}

                        <p className={styles.fixtureMeta}>
                          {[event.tournament, event.country].filter(Boolean).join(" · ") || "Match schedule"}
                        </p>
                      </article>
                    );
                  })}
                </div>

                {fixtureLimit < filteredFixtures.length && (
                  <div className={styles.moreRow}>
                    <button
                      type="button"
                      className={styles.actionBtn}
                      onClick={() => setFixtureLimit((limit) => limit + FIXTURE_STEP)}
                    >
                      Load more ({filteredFixtures.length - fixtureLimit} remaining)
                    </button>
                  </div>
                )}
              </>
            )}
          </section>
        )}
      </div>
    </main>
  );
}
