"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Image from "next/image";
import { Globe2, Play, RefreshCw, Search } from "lucide-react";
import type { MediaTitle } from "@/features/catalog/types";
import { getApiBase } from "@/features/catalog/api";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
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

const CHANNEL_STEP = 24;
const EVENT_STEP = 18;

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
  const pageRef = useRef<HTMLElement>(null);
  const [data, setData] = useState<SportsResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const [activeTab, setActiveTab] = useState<"channels" | "fixtures">("channels");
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

  useGSAP(() => {
    if (!pageRef.current || prefersReducedMotion()) return;
    const head = pageRef.current.querySelector("[data-sports-head]");
    if (head) {
      gsap.fromTo(
        head,
        { opacity: 0, y: 14 },
        { opacity: 1, y: 0, duration: 0.72, ease: motionEase, clearProps: "opacity,transform" },
      );
    }
  }, { scope: pageRef });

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
    <main className={`page-shell ${styles.page}`} ref={pageRef}>
      <header className={styles.header} data-sports-head>
        <div className={styles.titleBlock}>
          <h1>Sports</h1>
          {data && (
            <span className={styles.summary}>
              {data.channels.length} channels · {data.events.length} fixtures
            </span>
          )}
        </div>

        <div className={styles.headerActions}>
          <div className={styles.segmented} role="tablist" aria-label="Sports view">
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "channels"}
              className={activeTab === "channels" ? styles.segActive : undefined}
              onClick={() => setActiveTab("channels")}
            >
              Channels
            </button>
            <button
              type="button"
              role="tab"
              aria-selected={activeTab === "fixtures"}
              className={activeTab === "fixtures" ? styles.segActive : undefined}
              onClick={() => setActiveTab("fixtures")}
            >
              Fixtures
            </button>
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
            title="Refresh"
          >
            <RefreshCw size={15} strokeWidth={1.9} aria-hidden className={loading ? styles.spinning : undefined} />
          </button>
        </div>
      </header>

      {loading && !data ? (
        <div className={styles.state}>
          <SegmentLoader size="md" label="Loading sports feeds" />
          <p>Loading sports feeds…</p>
        </div>
      ) : error && !data ? (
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
      ) : activeTab === "channels" ? (
        <section className={styles.section} aria-label="Live channels">
          <div className={styles.toolbar}>
            <div className={styles.toolbarHeading}>
              <h2>Live channels</h2>
              <span className={styles.count}>{filteredChannels.length}</span>
              <span className={styles.rule} aria-hidden="true" />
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
              <div className={styles.channelList}>
                {filteredChannels.slice(0, channelLimit).map((channel) => (
                  <button
                    key={channel.id}
                    type="button"
                    className={styles.channelRow}
                    onClick={() => setActiveChannel(channel)}
                  >
                    <span className={styles.channelMark} aria-hidden="true">
                      <span className={styles.channelInitials}>
                        {channel.name.slice(0, 2).toUpperCase()}
                      </span>
                      <span className={styles.channelPlay}>
                        <Play size={13} fill="currentColor" />
                      </span>
                    </span>
                    <span className={styles.channelMeta}>
                      <strong>{channel.name}</strong>
                      <em>
                        {channel.country ? channel.country.toUpperCase() : "Global"}
                        {channel.languages && channel.languages.length > 0
                          ? ` · ${channel.languages.slice(0, 2).join(", ")}`
                          : ""}
                      </em>
                    </span>
                    <span className={styles.liveTag}>
                      <span className={styles.liveDot} aria-hidden="true" />
                      Live
                    </span>
                  </button>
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
      ) : (
        <section className={styles.section} aria-label="Live fixtures">
          <div className={styles.toolbarHeading}>
            <h2>Fixtures</h2>
            <span className={styles.count}>{filteredEvents.length}</span>
            <span className={styles.rule} aria-hidden="true" />
          </div>

          <div className={styles.categoryBar} role="tablist" aria-label="Filter by sport" data-lenis-prevent-horizontal>
            <button
              type="button"
              role="tab"
              aria-selected={categoryFilter === "all"}
              className={`${styles.catBtn} ${categoryFilter === "all" ? styles.catActive : ""}`}
              onClick={() => {
                setCategoryFilter("all");
                setEventLimit(EVENT_STEP);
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
                  setEventLimit(EVENT_STEP);
                }}
              >
                {category.name}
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
                    ? "LIVE"
                    : !event.status || event.status === "NS"
                      ? (event.time || "Scheduled")
                      : event.status;
                  return (
                    <article key={event.id} className={styles.eventCard}>
                      <div className={styles.eventTop}>
                        <span className={styles.eventCategory}>{event.category}</span>
                        <span className={`${styles.eventStatus} ${live ? styles.isLive : ""}`}>
                          {live && <span className={styles.liveDot} aria-hidden="true" />}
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

                      <p className={styles.eventMeta}>
                        {[event.tournament, event.country].filter(Boolean).join(" · ") || "Match schedule"}
                      </p>
                    </article>
                  );
                })}
              </div>

              {eventLimit < filteredEvents.length && (
                <div className={styles.moreRow}>
                  <button
                    type="button"
                    className={styles.actionBtn}
                    onClick={() => setEventLimit((limit) => limit + EVENT_STEP)}
                  >
                    Load more ({filteredEvents.length - eventLimit} remaining)
                  </button>
                </div>
              )}
            </>
          )}
        </section>
      )}
    </main>
  );
}
