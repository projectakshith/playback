"use client";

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
  homeScore?: string;
  awayScore?: string;
  leagueLogo?: string;
  time?: string;
  tournament?: string;
  country?: string;
  status?: string;
  source?: string;
  resolvable?: boolean;
  streams?: string[];
  streamLabels?: string[];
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
  streamLabels?: string[];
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

interface ParsedMatchMeta {
  homeTeam?: string;
  awayTeam?: string;
  homeBadge?: string;
  awayBadge?: string;
  leagueBadge?: string;
  tournament?: string;
  channelName?: string;
  time?: string;
}

const CHANNEL_STEP = 24;
const FIXTURE_STEP = 18;
const HERO_SLIDE_MS = 7000;

// Curated free ad-supported sports networks (Xumo / Pluto / Samsung TV Plus)
// shown in the "Free sports TV" shelf.
const FREE_SPORTS_PATTERNS: RegExp[] = [
  /^nbc sports now/i,
  /^fox sports$/i,
  /^cbs sports hq/i,
  /^nfl channel/i,
  /^the nba channel/i,
  /^mlb$/i,
  /^nhl/i,
  /^pga tour/i,
  /^tennis ?channel/i,
  /^uefa champions league/i,
  /^ufc$/i,
  /^golazo/i,
  /^dazn rise/i,
  /^red bull tv/i,
  /^sportsgrid/i,
  /^fubo sports/i,
  /^real madrid tv/i,
  /^be ?in sports xtra/i,
  /^laola1/i,
  /^rally\.?tv/i,
  /^sportdigital/i,
  /^premier sports/i,
  /^willow sports/i,
  /^golfpass/i,
  /^accd?n?$/i,
  /^big 12/i,
  /^swac/i,
];

// Curated, brand-diverse ordering for the "Top sports" shelf. One channel
// per recognizable network first so the rail is not filled by Sky Sports
// regional/Bundesliga clones.
const TOP_CHANNEL_PATTERNS: RegExp[] = [
  /^sky sports 1$/,
  /^espn$/,
  /^dazn 1$/,
  /^eurosport 1$/,
  /^tnt sports 1$/,
  /^bein sports$/,
  /^sky sports premier league$/,
  /^espn 2$/,
  /^dazn 2$/,
  /^eurosport 2$/,
  /^tnt sports 2$/,
  /^sky sports f1$/,
  /^sky sports cricket$/,
  /^sky sports football$/,
  /^laliga tv$/,
  /^premier sports 1$/,
  /^red bull tv$/,
  /^cbs sports golazo network$/,
  /^tudn$/,
  /^fox deportes$/,
  /^sky sports main event$/,
  /^sky sports mix$/,
  /^tnt sports 3$/,
  /^bein sports xtra$/,
];

// Extract clean transparent network logo from nuviosports.xyz wrapper URLs.
function extractChannelLogo(raw?: string): string | undefined {
  if (!raw) return undefined;
  try {
    const parsed = new URL(raw);
    if (parsed.hostname.includes("nuviosports") && parsed.searchParams.has("url")) {
      const inner = parsed.searchParams.get("url");
      if (inner && /^https?:\/\//i.test(inner)) return inner;
    }
    return raw;
  } catch {
    return raw;
  }
}

// Extract clean team crests and metadata from event fields or nuviosports wrapper params.
function parseEventMeta(event: SportsEvent): ParsedMatchMeta {
  const out: ParsedMatchMeta = {
    homeTeam: event.homeTeam,
    awayTeam: event.awayTeam,
    homeBadge: event.homeLogo,
    awayBadge: event.awayLogo,
    tournament: event.tournament,
    time: event.time,
  };

  const raw = event.background || event.poster;
  if (raw) {
    try {
      const parsed = new URL(raw);
      if (parsed.hostname.includes("nuviosports")) {
        const sp = parsed.searchParams;
        if (!out.homeTeam) out.homeTeam = sp.get("t1") || undefined;
        if (!out.awayTeam) out.awayTeam = sp.get("t2") || undefined;
        if (!out.homeBadge) out.homeBadge = sp.get("b1") || undefined;
        if (!out.awayBadge) out.awayBadge = sp.get("b2") || undefined;
        out.leagueBadge = sp.get("lb") || undefined;
        if (!out.tournament) out.tournament = sp.get("lg") || undefined;
        out.channelName = sp.get("ch") || undefined;
        if (!out.time) out.time = sp.get("tm") || undefined;
      }
    } catch {
      // Leave fallback values from event payload.
    }
  }

  if ((!out.homeTeam || !out.awayTeam) && event.event.includes(" vs ")) {
    const [left, right] = event.event.split(" vs ");
    if (!out.homeTeam) out.homeTeam = left?.trim();
    if (!out.awayTeam) out.awayTeam = right?.trim();
  }

  return out;
}

function teamInitials(name?: string): string {
  if (!name) return "";
  const words = name.replace(/[^A-Za-z0-9 ]/g, " ").split(/\s+/).filter(Boolean);
  if (words.length === 0) return "";
  if (words.length === 1) return words[0].slice(0, 2).toUpperCase();
  return `${words[0][0]}${words[1][0]}`.toUpperCase();
}

function CrestImage({ src, size, alt = "", fallbackText }: { src?: string; size: number; alt?: string; fallbackText?: string }) {
  const [failed, setFailed] = useState(false);
  if (!src || failed) {
    if (!fallbackText) return null;
    return (
      <span className={styles.crestFallback} style={{ width: size, height: size, fontSize: Math.max(10, Math.round(size * 0.34)) }} aria-hidden>
        {fallbackText}
      </span>
    );
  }
  return (
    <Image
      src={src}
      alt={alt}
      width={size}
      height={size}
      unoptimized
      loading="lazy"
      className={styles.crest}
      style={{ width: size, height: size }}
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

function liveSportsPlan(id: string, name: string, streams: string[], labels?: string[]): PlaybackPlan {
  return {
    titleId: `sports-${id}`,
    mode: "live",
    sources: streams.map((url, index) => ({
      id: `sports-${id}-${index}`,
      label: labels?.[index]?.trim() || `${name} · Source ${index + 1}`,
      type: "hls" as const,
      url,
      quality: "Live",
      live: true,
    })),
    skipSegments: [],
  };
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
  const [failed, setFailed] = useState(false);
  const rawPoster = channel.poster?.trim();
  const isBanner = Boolean(rawPoster && /nuviosports\.xyz\/img\?/.test(rawPoster));
  const logoSrc = useMemo(() => extractChannelLogo(channel.poster), [channel.poster]);
  const artSrc = isBanner ? rawPoster : logoSrc;
  const showArt = Boolean(artSrc) && !failed;
  const meta = opening
    ? "Connecting…"
    : [
        channel.country ? channel.country.toUpperCase() : "",
        channel.languages && channel.languages.length > 0 ? channel.languages.slice(0, 2).join(", ") : "",
      ].filter(Boolean).join(" · ") || "Live network";

  return (
    <button
      type="button"
      className={styles.channelCard}
      disabled={disabled}
      aria-busy={opening || undefined}
      onClick={onOpen}
    >
      <span className={styles.channelTile}>
        {showArt && artSrc ? (
          <Image
            src={artSrc}
            alt=""
            fill
            unoptimized
            loading="lazy"
            sizes="240px"
            className={isBanner ? styles.channelBanner : styles.channelLogo}
            onError={() => setFailed(true)}
          />
        ) : (
          <span className={styles.channelMonogram} aria-hidden>
            {teamInitials(channel.name) || "TV"}
          </span>
        )}
        {isBanner && <span className={styles.channelShade} aria-hidden />}
        <span className={styles.channelLiveBadge}>
          <span className={styles.liveDot} aria-hidden />
          LIVE
        </span>
        <span className={styles.tilePlay} aria-hidden>
          {opening ? <span className={styles.spinner} /> : <Play size={17} fill="currentColor" />}
        </span>
      </span>
      <span className={styles.cardMeta}>
        <strong>{channel.name}</strong>
        <em>{meta}</em>
      </span>
    </button>
  );
}

function MatchCard({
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
  const meta = useMemo(() => parseEventMeta(event), [event]);
  const [artFailed, setArtFailed] = useState(false);
  const rawArt = (event.background || event.poster || "").trim();
  const art = rawArt && !artFailed ? rawArt : "";
  const isLive = (event.status ?? "").toLowerCase() === "live";
  const hasMatchup = Boolean(meta.homeTeam && meta.awayTeam);
  const subText = opening
    ? "Finding stream…"
    : [meta.tournament, meta.channelName || event.country].filter(Boolean).join(" · ") || event.category;

  return (
    <button
      type="button"
      className={styles.matchCard}
      disabled={disabled}
      aria-busy={opening || undefined}
      onClick={onOpen}
    >
      <span className={`${styles.matchTile} ${art ? styles.matchTileArt : ""}`}>
        {art && (
          <img
            src={art}
            alt=""
            loading="lazy"
            className={styles.matchArt}
            onError={() => setArtFailed(true)}
          />
        )}
        {art && <span className={styles.matchShade} aria-hidden />}
        <span className={styles.matchTop}>
          <span className={styles.matchCat}>{event.category || "Sports"}</span>
          <span className={`${styles.matchStatus} ${isLive ? styles.matchLive : ""}`}>
            {isLive && <span className={styles.liveDot} aria-hidden />}
            {isLive ? "LIVE" : meta.time || "Scheduled"}
          </span>
        </span>

        {!art && (hasMatchup ? (
          <span className={styles.matchCrests}>
            <span className={styles.matchSide}>
              <CrestImage src={meta.homeBadge} size={42} fallbackText={teamInitials(meta.homeTeam)} />
            </span>
            <span className={styles.matchVs}>VS</span>
            <span className={styles.matchSide}>
              <CrestImage src={meta.awayBadge} size={42} fallbackText={teamInitials(meta.awayTeam)} />
            </span>
          </span>
        ) : (
          <span className={styles.matchHeadline}>{event.event}</span>
        ))}

        <span className={styles.matchPlay} aria-hidden>
          {opening ? <span className={styles.spinner} /> : <Play size={22} fill="currentColor" />}
        </span>
      </span>

      <span className={styles.cardMeta}>
        <strong>{event.event}</strong>
        <em>{subText}</em>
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
          <ChevronLeft size={18} strokeWidth={1.8} aria-hidden />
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
          <ChevronRight size={18} strokeWidth={1.8} aria-hidden />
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
        {channels.map((channel, index) => (
          <ChannelCard
            key={`${channel.id}-${index}`}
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

  const channels = useMemo(() => data?.channels ?? [], [data]);
  const events = useMemo(() => data?.events ?? [], [data]);

  const playableEvents = useMemo(
    () => events.filter((event) => event.resolvable === true || (event.streams?.length ?? 0) > 0),
    [events],
  );
  const fixtures = useMemo(
    () => events.filter((event) => event.resolvable !== true && (event.streams?.length ?? 0) === 0),
    [events],
  );

  const heroEvents = useMemo(() => {
    const withCrests = playableEvents.filter((event) => {
      const m = parseEventMeta(event);
      return Boolean(m.homeBadge || m.awayBadge);
    });
    return (withCrests.length > 0 ? withCrests : playableEvents).slice(0, 6);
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
  const activeHeroMeta = useMemo(() => (activeHero ? parseEventMeta(activeHero) : null), [activeHero]);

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
    const picked: SportsChannel[] = [];
    const used = new Set<string>();
    for (const pattern of TOP_CHANNEL_PATTERNS) {
      const match = pool.find((channel) => !used.has(channel.id) && pattern.test(channel.name.trim().toLowerCase()));
      if (match) {
        used.add(match.id);
        picked.push(match);
      }
    }
    if (picked.length < 24) {
      const extra = [...pool].sort((a, b) => a.name.localeCompare(b.name));
      for (const channel of extra) {
        if (picked.length >= 24) break;
        if (used.has(channel.id)) continue;
        if (/^sky sports (bundesliga|\d+)$/.test(channel.name.trim().toLowerCase())) continue;
        used.add(channel.id);
        picked.push(channel);
      }
    }
    return picked.slice(0, 24);
  }, [channels]);

  const indianChannels = useMemo(() => {
    const matcher = /(star sports|star sport|sony sports|sony ten|ten sports|dd sports|sports18|jiohotstar|hotstar|willow cricket|kabaddi|cricket)/i;
    return channels
      .filter((channel) => (channel.country ?? "").toLowerCase() === "in" || matcher.test(channel.name))
      .sort((a, b) => Number(Boolean(b.poster)) - Number(Boolean(a.poster)) || a.name.localeCompare(b.name))
      .slice(0, 28);
  }, [channels]);

  const f1Channels = useMemo(() => {
    const matcher = /(\bf1\b|formula\s*1|formula1|motogp|motorsport|racing|grand prix)/i;
    return channels
      .filter((channel) => matcher.test(channel.name))
      .sort((a, b) => Number(Boolean(b.poster)) - Number(Boolean(a.poster)) || a.name.localeCompare(b.name))
      .slice(0, 24);
  }, [channels]);

  const freeChannels = useMemo(() => {
    const sources = new Set(["xumo", "pluto", "samsung"]);
    const pool = channels.filter((channel) => {
      if (!channel.poster) return false;
      if (sources.has(channel.source ?? "")) return true;
      return FREE_SPORTS_PATTERNS.some((pattern) => pattern.test(channel.name.trim()));
    });
    const rank = (name: string) => {
      const index = FREE_SPORTS_PATTERNS.findIndex((pattern) => pattern.test(name.trim()));
      if (index !== -1) return index;
      return sources.has("") ? 0 : 999;
    };
    return [...pool]
      .sort((a, b) => rank(a.name) - rank(b.name) || a.name.localeCompare(b.name))
      .slice(0, 28);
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
    if (fixtures.length > 0) {
      for (const event of fixtures) {
        const name = event.category || "Other";
        map.set(name, (map.get(name) ?? 0) + 1);
      }
    } else {
      for (const category of data?.categories ?? []) map.set(category.name, category.count);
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

  const fetchLiveStreams = async (id: string): Promise<{ streams: string[]; labels: string[] }> => {
    const response = await fetch(`${getApiBase()}/api/sports/streams?id=${encodeURIComponent(id)}`, {
      cache: "no-store",
    });
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const payload = (await response.json()) as { streams?: string[]; labels?: string[] };
    return {
      streams: Array.isArray(payload.streams) ? payload.streams : [],
      labels: Array.isArray(payload.labels) ? payload.labels : [],
    };
  };

  const openChannel = (channel: SportsChannel) => {
    void openLiveSports({
      id: channel.id,
      name: channel.name,
      streams: channel.streams,
      streamLabels: channel.streamLabels,
      resolvable: channel.resolvable,
    });
  };

  const openLiveSports = async (input: {
    id: string;
    name: string;
    streams?: string[];
    streamLabels?: string[];
    resolvable?: boolean;
  }) => {
    if (openingId) return;
    setOpenError(null);
    let streams = input.streams ?? [];
    let labels = input.streamLabels ?? [];
    if (streams.length === 0 && input.resolvable) {
      setOpeningId(input.id);
      try {
        const resolved = await fetchLiveStreams(input.id);
        streams = resolved.streams;
        labels = resolved.labels;
      } catch {
        setOpeningId(null);
        setOpenError(`Could not load a live stream for ${input.name}. Try another source.`);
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
      plan: liveSportsPlan(input.id, input.name, streams, labels),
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
          <SegmentLoader size="md" variant="whip" label="Loading sports" />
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
            className={styles.moreBtn}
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

  const heroMetaLine = [
    activeHeroMeta?.tournament,
    activeHeroMeta?.channelName,
    activeHeroMeta?.time,
  ].filter(Boolean).join(" · ");

  return (
    <main className={styles.page}>
      <section
        className={styles.hero}
        aria-label="Featured live sports"
        onMouseEnter={() => setHeroPaused(true)}
        onMouseLeave={() => setHeroPaused(false)}
      >
        {activeHero && (activeHero.background || activeHero.poster) && (
          <img
            className={styles.heroBackdrop}
            src={activeHero.background || activeHero.poster}
            alt=""
            aria-hidden
          />
        )}
        <div className={styles.heroGlow} aria-hidden />
        <div className={styles.heroInner}>
          <div className={styles.heroTop}>
            <div className={styles.eyebrow}>
              <span className={styles.liveDot} aria-hidden />
              <span>LIVE</span>
              {activeHero?.category && (
                <>
                  <span className={styles.sep}>·</span>
                  <span>{activeHero.category}</span>
                </>
              )}
              {data && (
                <>
                  <span className={styles.sep}>·</span>
                  <span className={styles.mutedStat}>
                    {playableEvents.length} live · {data.channels.length} channels
                  </span>
                </>
              )}
            </div>

            <button
              type="button"
              className={styles.refreshBtn}
              onClick={() => {
                setLoading(true);
                setReloadKey((key) => key + 1);
              }}
              disabled={loading}
              aria-label="Refresh sports feeds"
            >
              <RefreshCw size={14} strokeWidth={1.9} aria-hidden className={loading ? styles.spinning : undefined} />
              <span>Refresh</span>
            </button>
          </div>

          <div className={styles.heroStage} key={activeHero?.id ?? "fallback"}>
            <div className={styles.heroCopy}>
              <h1>{activeHero?.event ?? "Live sports"}</h1>
              <p className={styles.heroMeta}>
                {heroMetaLine || "Live broadcasts, 24/7 sports networks, and today's schedule."}
              </p>

              <div className={styles.heroActions}>
                {activeHero && (
                  <button
                    type="button"
                    className={styles.watchBtn}
                    disabled={openingId !== null}
                    onClick={() =>
                      void openLiveSports({
                        id: activeHero.id,
                        name: activeHero.event,
                        streams: activeHero.streams,
                        streamLabels: activeHero.streamLabels,
                        resolvable: activeHero.resolvable,
                      })
                    }
                  >
                    {openingId === activeHero.id ? (
                      <span className={styles.spinnerDark} aria-hidden />
                    ) : (
                      <Play size={15} fill="currentColor" aria-hidden />
                    )}
                    <span>{openingId === activeHero.id ? "Connecting…" : "Watch live"}</span>
                  </button>
                )}

                {heroEvents.length > 1 && (
                  <div className={styles.heroPicker} role="group" aria-label="Select featured match">
                    {heroEvents.map((event, index) => (
                      <button
                        key={event.id}
                        type="button"
                        className={`${styles.pickerBar} ${index === activeHeroIndex ? styles.pickerBarActive : ""}`}
                        aria-label={`Show ${event.event}`}
                        aria-current={index === activeHeroIndex}
                        onClick={() => setHeroIndex(index)}
                      />
                    ))}
                  </div>
                )}
              </div>
            </div>

            {activeHeroMeta && (activeHeroMeta.homeBadge || activeHeroMeta.awayBadge) && (
              <div className={styles.heroMatchup} aria-hidden>
                <div className={styles.heroTeam}>
                  <CrestImage src={activeHeroMeta.homeBadge} size={86} fallbackText={teamInitials(activeHeroMeta.homeTeam)} />
                  {activeHeroMeta.homeTeam && <span>{activeHeroMeta.homeTeam}</span>}
                </div>
                <span className={styles.heroVs}>VS</span>
                <div className={styles.heroTeam}>
                  <CrestImage src={activeHeroMeta.awayBadge} size={86} fallbackText={teamInitials(activeHeroMeta.awayTeam)} />
                  {activeHeroMeta.awayTeam && <span>{activeHeroMeta.awayTeam}</span>}
                </div>
              </div>
            )}
          </div>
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
              {playableEvents.map((event, index) => (
                <MatchCard
                  key={`${event.id}-${index}`}
                  event={event}
                  opening={openingId === event.id}
                  disabled={openingId !== null}
                  onOpen={() =>
                    void openLiveSports({
                      id: event.id,
                      name: event.event,
                      streams: event.streams,
                      streamLabels: event.streamLabels,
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
              {indianEvents.map((event, index) => (
                <MatchCard
                  key={`${event.id}-${index}`}
                  event={event}
                  opening={openingId === event.id}
                  disabled={openingId !== null}
                  onOpen={() =>
                    void openLiveSports({
                      id: event.id,
                      name: event.event,
                      streams: event.streams,
                      streamLabels: event.streamLabels,
                      resolvable: event.resolvable,
                    })
                  }
                />
              ))}
              {indianChannels.map((channel, index) => (
                <ChannelCard
                  key={`${channel.id}-${index}`}
                  channel={channel}
                  opening={openingId === channel.id}
                  disabled={openingId !== null}
                  onOpen={() => openChannel(channel)}
                />
              ))}
            </Rail>
          </section>
        )}

        <ChannelRail heading="Free sports TV" channels={freeChannels} openingId={openingId} onOpen={openChannel} />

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
              {f1Events.map((event, index) => (
                <MatchCard
                  key={`${event.id}-${index}`}
                  event={event}
                  opening={openingId === event.id}
                  disabled={openingId !== null}
                  onOpen={() =>
                    void openLiveSports({
                      id: event.id,
                      name: event.event,
                      streams: event.streams,
                      streamLabels: event.streamLabels,
                      resolvable: event.resolvable,
                    })
                  }
                />
              ))}
              {f1Channels.map((channel, index) => (
                <ChannelCard
                  key={`${channel.id}-${index}`}
                  channel={channel}
                  opening={openingId === channel.id}
                  disabled={openingId !== null}
                  onOpen={() => openChannel(channel)}
                />
              ))}
            </Rail>
          </section>
        )}

        {fixtures.length > 0 && (
          <section className={styles.section} aria-label="Scores and fixtures">
            <div className={styles.shelfHead}>
              <div className={styles.toolbarHeading}>
                <h2>Scores &amp; fixtures</h2>
                <span className={styles.count}>{filteredFixtures.length}</span>
                <span className={styles.rule} aria-hidden />
              </div>
            </div>

            <div className={styles.tabBar} role="tablist" aria-label="Filter schedule by sport" data-lenis-prevent-horizontal>
              <button
                type="button"
                role="tab"
                aria-selected={categoryFilter === "all"}
                className={`${styles.tab} ${categoryFilter === "all" ? styles.tabActive : ""}`}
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
                  className={`${styles.tab} ${categoryFilter === category.name ? styles.tabActive : ""}`}
                  onClick={() => {
                    setCategoryFilter(category.name);
                    setFixtureLimit(FIXTURE_STEP);
                  }}
                >
                  {category.name}
                  <span>{category.count}</span>
                </button>
              ))}
            </div>

            {filteredFixtures.length === 0 ? (
              <p className={styles.empty}>No fixtures right now for this sport.</p>
            ) : (
              <>
                <div className={styles.fixtureList}>
                  {filteredFixtures.slice(0, fixtureLimit).map((event, index) => {
                    const live = (event.status ?? "").toLowerCase() === "live";
                    const statusLabel = live
                      ? "LIVE"
                      : !event.status || event.status === "NS"
                        ? event.time || "Scheduled"
                        : event.status;
                    return (
                      <article key={`${event.id}-${index}`} className={styles.fixtureRow}>
                        <div className={styles.fixtureTimeCol}>
                          <span className={`${styles.fixtureStatus} ${live ? styles.matchLive : ""}`}>
                            {live && <span className={styles.liveDot} aria-hidden />}
                            {statusLabel}
                          </span>
                          <span className={styles.fixtureCat}>{event.category}</span>
                        </div>

                        <div className={styles.fixtureMain}>
                          <h3>{event.event}</h3>
                          {(event.homeTeam || event.awayTeam) && (
                            <div className={styles.teams}>
                              <CrestImage src={event.homeLogo} size={24} fallbackText={teamInitials(event.homeTeam)} />
                              <span>{event.homeTeam || "TBD"}</span>
                              {event.homeScore && <b className={styles.teamScore}>{event.homeScore}</b>}
                              <em>{event.homeScore || event.awayScore ? "–" : "vs"}</em>
                              {event.awayScore && <b className={styles.teamScore}>{event.awayScore}</b>}
                              <span>{event.awayTeam || "TBD"}</span>
                              <CrestImage src={event.awayLogo} size={24} fallbackText={teamInitials(event.awayTeam)} />
                            </div>
                          )}
                        </div>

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
                      className={styles.moreBtn}
                      onClick={() => setFixtureLimit((limit) => limit + FIXTURE_STEP)}
                    >
                      Show more · {filteredFixtures.length - fixtureLimit} remaining
                    </button>
                  </div>
                )}
              </>
            )}
          </section>
        )}

        <section className={styles.section} aria-label="All sports channels">
          <div className={styles.toolbar}>
            <div className={styles.toolbarHeading}>
              <h2>All channels</h2>
              <span className={styles.count}>{filteredChannels.length}</span>
              <span className={styles.rule} aria-hidden />
            </div>
            <div className={styles.filters}>
              <label className={styles.field}>
                <Search size={14} strokeWidth={1.8} aria-hidden />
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
              <label className={styles.field}>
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
                {filteredChannels.slice(0, channelLimit).map((channel, index) => (
                  <ChannelCard
                    key={`${channel.id}-${index}`}
                    channel={channel}
                    opening={openingId === channel.id}
                    disabled={openingId !== null}
                    onOpen={() => openChannel(channel)}
                  />
                ))}
              </div>
              {channelLimit < filteredChannels.length && (
                <div className={styles.moreRow}>
                  <button
                    type="button"
                    className={styles.moreBtn}
                    onClick={() => setChannelLimit((limit) => limit + CHANNEL_STEP)}
                  >
                    Show more · {filteredChannels.length - channelLimit} remaining
                  </button>
                </div>
              )}
            </>
          )}
        </section>


      </div>
    </main>
  );
}
