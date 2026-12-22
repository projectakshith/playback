"use client";

import { useEffect, useMemo, useState } from "react";
import { CalendarClock, Globe2, Play, Radio, RefreshCw, Search, Trophy, Tv2 } from "lucide-react";
import type { MediaTitle } from "@/features/catalog/types";
import { getApiBase } from "@/features/catalog/api";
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
}

interface SportsResponse {
  events: SportsEvent[];
  categories: SportsCategory[];
  channels: SportsChannel[];
  updatedAt?: string;
  warnings?: string[];
}

const CHANNEL_STEP = 30;
const EVENT_STEP = 18;

function sportsTitle(channel: SportsChannel): MediaTitle {
  return {
    id: `sports-${channel.id}`,
    title: channel.name,
    kind: "movie",
    year: 0,
    genres: ["Live Sports"],
    synopsis: "",
    artwork: "",
  };
}

function sportsPlan(channel: SportsChannel): PlaybackPlan {
  return {
    titleId: `sports-${channel.id}`,
    mode: "live",
    sources: channel.streams.map((url, index) => ({
      id: `sports-${channel.id}-${index}`,
      label: `${channel.name} · Live`,
      type: "hls" as const,
      url,
      quality: "Live",
    })),
    skipSegments: [],
  };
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
  const [eventLimit, setEventLimit] = useState(EVENT_STEP);
  const [activeChannel, setActiveChannel] = useState<SportsChannel | null>(null);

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

  const countries = useMemo(() => {
    const set = new Set<string>();
    for (const channel of data?.channels ?? []) {
      if (channel.country) set.add(channel.country.toLowerCase());
    }
    return Array.from(set).sort();
  }, [data]);

  const categories = useMemo(() => {
    const map = new Map<string, number>();
    for (const category of data?.categories ?? []) map.set(category.name, category.count);
    if (map.size === 0) {
      for (const event of data?.events ?? []) {
        map.set(event.category, (map.get(event.category) ?? 0) + 1);
      }
    }
    return Array.from(map.entries())
      .map(([name, count]) => ({ name, count }))
      .sort((a, b) => b.count - a.count || a.name.localeCompare(b.name));
  }, [data]);

  const filteredChannels = useMemo(() => {
    const needle = query.trim().toLowerCase();
    return (data?.channels ?? []).filter((channel) => {
      if (countryFilter !== "all" && (channel.country ?? "").toLowerCase() !== countryFilter) return false;
      if (!needle) return true;
      return (
        channel.name.toLowerCase().includes(needle) ||
        (channel.country ?? "").toLowerCase().includes(needle) ||
        (channel.languages ?? []).some((lang) => lang.toLowerCase().includes(needle))
      );
    });
  }, [data, query, countryFilter]);

  const filteredEvents = useMemo(() => {
    return (data?.events ?? []).filter((event) => {
      return categoryFilter === "all" || event.category === categoryFilter;
    });
  }, [data, categoryFilter]);

  useEffect(() => {
    if (!activeChannel) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape") setActiveChannel(null);
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [activeChannel]);

  if (activeChannel) {
    return (
      <CustomPlayer
        key={activeChannel.id}
        title={sportsTitle(activeChannel)}
        plan={sportsPlan(activeChannel)}
        backHref="/sports"
      />
    );
  }

  return (
    <main className={`page-shell ${styles.page}`}>
      <div className={styles.header}>
        <div>
          <span className={styles.eyebrow}>
            <Trophy size={13} aria-hidden /> Live sports
          </span>
          <h1>Sports</h1>
          <p>Live fixtures and public sports channels, updated automatically.</p>
        </div>
        <div className={styles.stats}>
          <div className={styles.stat}>
            <Tv2 size={15} aria-hidden />
            <strong>{data?.channels.length ?? 0}</strong>
            <span>channels</span>
          </div>
          <div className={styles.stat}>
            <CalendarClock size={15} aria-hidden />
            <strong>{data?.events.length ?? 0}</strong>
            <span>fixtures</span>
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
            <RefreshCw size={15} aria-hidden className={loading ? styles.spinning : undefined} />
          </button>
        </div>
      </div>

      {loading && !data ? (
        <div className={styles.state}>
          <span className={styles.spinner} aria-hidden />
          <p>Loading live sports…</p>
        </div>
      ) : error && !data ? (
        <div className={styles.state}>
          <p>{error}</p>
          <button type="button" className={styles.retryBtn} onClick={() => setReloadKey((key) => key + 1)}>
            Try again
          </button>
        </div>
      ) : (
        <>
          <section className={styles.section} aria-labelledby="sports-channels-title">
            <div className={styles.sectionHead}>
              <div>
                <h2 id="sports-channels-title">Live channels</h2>
                <p>{filteredChannels.length} channels available</p>
              </div>
              <div className={styles.filters}>
                <label className={styles.searchBox}>
                  <Search size={15} aria-hidden />
                  <input
                    type="search"
                    placeholder="Search channels or countries"
                    value={query}
                    onChange={(event) => {
                      setQuery(event.target.value);
                      setChannelLimit(CHANNEL_STEP);
                    }}
                  />
                </label>
                <label className={styles.selectBox}>
                  <Globe2 size={14} aria-hidden />
                  <select
                    value={countryFilter}
                    onChange={(event) => {
                      setCountryFilter(event.target.value);
                      setChannelLimit(CHANNEL_STEP);
                    }}
                    aria-label="Filter channels by country"
                  >
                    <option value="all">All countries</option>
                    {countries.map((country) => (
                      <option key={country} value={country}>{country.toUpperCase()}</option>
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
                    <article key={channel.id} className={styles.channelCard}>
                      <div className={styles.channelAvatar} aria-hidden>
                        {channel.name.slice(0, 2).toUpperCase()}
                      </div>
                      <div className={styles.channelMeta}>
                        <h3>{channel.name}</h3>
                        <p>
                          {channel.country ? channel.country.toUpperCase() : "Global"}
                          {channel.languages && channel.languages.length > 0
                            ? ` · ${channel.languages.slice(0, 3).join(", ")}`
                            : ""}
                        </p>
                      </div>
                      <button
                        type="button"
                        className={styles.watchBtn}
                        onClick={() => setActiveChannel(channel)}
                      >
                        <Play size={14} fill="currentColor" aria-hidden />
                        Watch
                      </button>
                    </article>
                  ))}
                </div>
                {channelLimit < filteredChannels.length && (
                  <div className={styles.moreRow}>
                    <button
                      type="button"
                      className={styles.moreBtn}
                      onClick={() => setChannelLimit((limit) => limit + CHANNEL_STEP)}
                    >
                      Show more channels ({filteredChannels.length - channelLimit} left)
                    </button>
                  </div>
                )}
              </>
            )}
          </section>

          <section className={styles.section} aria-labelledby="sports-events-title">
            <div className={styles.sectionHead}>
              <div>
                <h2 id="sports-events-title">Live fixtures</h2>
                <p>{filteredEvents.length} events across {categories.length} sports</p>
              </div>
            </div>

            <div className={styles.categoryPills}>
              <button
                type="button"
                className={`${styles.pill} ${categoryFilter === "all" ? styles.pillActive : ""}`}
                onClick={() => {
                  setCategoryFilter("all");
                  setEventLimit(EVENT_STEP);
                }}
              >
                All <span>{data?.events.length ?? 0}</span>
              </button>
              {categories.map((category) => (
                <button
                  key={category.name}
                  type="button"
                  className={`${styles.pill} ${categoryFilter === category.name ? styles.pillActive : ""}`}
                  onClick={() => {
                    setCategoryFilter(category.name);
                    setEventLimit(EVENT_STEP);
                  }}
                >
                  {category.name} <span>{category.count}</span>
                </button>
              ))}
            </div>

            {filteredEvents.length === 0 ? (
              <p className={styles.empty}>No fixtures right now for this sport.</p>
            ) : (
              <>
                <div className={styles.eventGrid}>
                  {filteredEvents.slice(0, eventLimit).map((event) => {
                    const live = (event.status ?? "").toLowerCase() === "live";
                    const statusLabel = live
                      ? "Live"
                      : !event.status || event.status === "NS"
                        ? (event.time || "Scheduled")
                        : event.status;
                    return (
                      <article key={event.id} className={styles.eventCard}>
                        <div className={styles.eventTop}>
                          <span className={styles.eventCategory}>{event.category}</span>
                          <span className={`${styles.eventStatus} ${live ? styles.live : ""}`}>
                            <Radio size={11} aria-hidden />
                            {statusLabel}
                          </span>
                        </div>
                        <h3>{event.event}</h3>
                        {(event.homeTeam || event.awayTeam) && (
                          <div className={styles.teams}>
                            {event.homeLogo && <img src={event.homeLogo} alt="" loading="lazy" />}
                            <span>{event.homeTeam || "TBD"}</span>
                            <em>vs</em>
                            <span>{event.awayTeam || "TBD"}</span>
                            {event.awayLogo && <img src={event.awayLogo} alt="" loading="lazy" />}
                          </div>
                        )}
                        <p className={styles.eventMeta}>
                          {[event.tournament, event.country, event.time].filter(Boolean).join(" · ") || "Live schedule"}
                        </p>
                      </article>
                    );
                  })}
                </div>
                {eventLimit < filteredEvents.length && (
                  <div className={styles.moreRow}>
                    <button
                      type="button"
                      className={styles.moreBtn}
                      onClick={() => setEventLimit((limit) => limit + EVENT_STEP)}
                    >
                      Show more fixtures ({filteredEvents.length - eventLimit} left)
                    </button>
                  </div>
                )}
              </>
            )}
          </section>
        </>
      )}
    </main>
  );
}
