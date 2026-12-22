"use client";

import { useEffect, useState } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { CustomPlayer } from "./custom-player";
import type { PlaybackPlan } from "./types";
import styles from "./player-view.module.css";

const API_BASE = (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/$/, "");

const PROVIDERS: { id: string; label: string }[] = [
  { id: "cyneva", label: "Cyneva" },
  { id: "punkflix", label: "Punkflix" },
  { id: "playapi", label: "PlayAPI" },
  { id: "movenerds", label: "Movenerds" },
  { id: "novahd", label: "NovaHD" },
  { id: "vuflix", label: "Vuflix" },
  { id: "movix", label: "Movix" },
  { id: "rivo", label: "Rivo" },
  { id: "yenime", label: "YeniMe" },
  { id: "flikhub", label: "FlikHub" },
];

type ProviderStatus = "queued" | "querying" | "ok" | "empty" | "error" | "skipped";

interface ProviderProgress {
  status: ProviderStatus;
  sources?: number;
  latencyMs?: number;
  error?: string;
}

interface ProgressEvent {
  type: "provider" | "done";
  provider?: string;
  status?: ProviderStatus;
  sources?: number;
  latencyMs?: number;
  error?: string;
  plan?: PlaybackPlan;
}

const fallbackPlan = (titleId: string): PlaybackPlan => ({
  titleId,
  mode: "preview",
  sources: [
    {
      id: "mux-hls-demo",
      label: "Big Buck Bunny · Adaptive HLS",
      type: "hls",
      url: "https://test-streams.mux.dev/x36xhzz/x36xhzz.m3u8",
      quality: "Auto (up to 1080p)",
      demo: true,
    },
  ],
  skipSegments: [
    { type: "intro", startMs: 5000, endMs: 28000, source: "demo" },
  ],
});

interface PlayerViewProps {
  title: MediaTitle;
  related?: MediaTitle[];
  season?: number;
  episode?: number;
}

function statusText(progress: ProviderProgress | undefined): string {
  switch (progress?.status) {
    case "ok":
      return `${progress.sources ?? 0} source${progress.sources === 1 ? "" : "s"}`;
    case "empty":
      return "no sources";
    case "error":
      return "failed";
    case "skipped":
      return "cooling down";
    case "querying":
      return "querying…";
    default:
      return "waiting";
  }
}

export function PlayerView({ title, season = 1, episode = 1 }: PlayerViewProps) {
  const requestKey = `${title.id}:${season}:${episode}`;
  const [loaded, setLoaded] = useState<{ key: string; plan: PlaybackPlan } | null>(null);
  const [progressState, setProgressState] = useState<{ key: string; providers: Record<string, ProviderProgress> }>({
    key: "",
    providers: {},
  });
  const [elapsedState, setElapsedState] = useState<{ key: string; seconds: number }>({ key: "", seconds: 0 });
  const plan = loaded?.key === requestKey ? loaded.plan : null;
  const providers = progressState.key === requestKey ? progressState.providers : {};
  const elapsed = elapsedState.key === requestKey ? elapsedState.seconds : 0;
  const isSeries = title.kind === "series" || title.id.startsWith("tv-");

  useEffect(() => {
    const started = Date.now();
    const timer = window.setInterval(() => {
      setElapsedState({ key: requestKey, seconds: Math.floor((Date.now() - started) / 1000) });
    }, 1000);
    return () => window.clearInterval(timer);
  }, [requestKey]);

  useEffect(() => {
    const controller = new AbortController();
    let mounted = true;

    const query = new URLSearchParams({ title: title.title });
    if (title.year > 0) query.set("year", String(title.year));
    if (isSeries) {
      query.set("season", String(season));
      query.set("episode", String(episode));
    }
    const queryString = query.toString();
    const eventsURL = `${API_BASE}/api/playback/events/${encodeURIComponent(title.id)}?${queryString}`;
    const planURL = `${API_BASE}/api/playback/${encodeURIComponent(title.id)}?${queryString}`;

    const mergeProvider = (provider: string, update: Partial<ProviderProgress>) => {
      if (!mounted) return;
      setProgressState((prev) => {
        const base = prev.key === requestKey ? prev.providers : {};
        return {
          key: requestKey,
          providers: { ...base, [provider]: { ...(base[provider] ?? { status: "queued" }), ...update } },
        };
      });
    };

    const consumeEvents = async () => {
      const res = await fetch(eventsURL, { signal: controller.signal });
      if (!res.ok) throw new Error(`events HTTP ${res.status}`);
      if (!res.body) throw new Error("events stream unavailable");

      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buffer = "";
      let donePlan: PlaybackPlan | null = null;

      const handleLine = (raw: string) => {
        const line = raw.trim();
        if (!line) return;
        let event: ProgressEvent;
        try {
          event = JSON.parse(line) as ProgressEvent;
        } catch {
          return;
        }
        if (event.type === "provider" && event.provider) {
          mergeProvider(event.provider, {
            status: event.status ?? "queued",
            sources: event.sources,
            latencyMs: event.latencyMs,
            error: event.error,
          });
        } else if (event.type === "done" && event.plan) {
          donePlan = event.plan;
        }
      };

      for (;;) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        let newline = buffer.indexOf("\n");
        while (newline >= 0) {
          handleLine(buffer.slice(0, newline));
          buffer = buffer.slice(newline + 1);
          newline = buffer.indexOf("\n");
        }
      }
      buffer += decoder.decode();
      if (buffer.trim()) handleLine(buffer);

      if (!donePlan) throw new Error("progress stream ended without a plan");
      return donePlan;
    };

    const loadPlan = async () => {
      try {
        const data = await consumeEvents();
        if (mounted) setLoaded({ key: requestKey, plan: data });
        return;
      } catch (error) {
        if (!mounted || controller.signal.aborted) return;
        console.warn("playback progress stream failed, falling back to JSON plan", error);
      }

      try {
        const res = await fetch(planURL, { signal: controller.signal });
        if (!res.ok) throw new Error(`plan HTTP ${res.status}`);
        const data = (await res.json()) as PlaybackPlan;
        if (mounted) setLoaded({ key: requestKey, plan: data });
      } catch (error) {
        if (!mounted || controller.signal.aborted) return;
        console.warn("playback plan unavailable, using preview fallback", error);
        setLoaded({ key: requestKey, plan: fallbackPlan(title.id) });
      }
    };

    void loadPlan();

    return () => {
      mounted = false;
      controller.abort();
    };
  }, [title.id, title.title, title.year, isSeries, season, episode, requestKey]);

  if (!plan) {
    const queriedCount = Object.values(providers).filter((item) => item.status === "querying").length;
    const doneCount = Object.values(providers).filter((item) => item.status !== "queued" && item.status !== "querying").length;

    return (
      <div className={styles.loading} role="status" aria-live="polite">
        <div className={styles.spinner} aria-hidden />
        <p className={styles.loadingTitle}>Finding sources…</p>
        <p className={styles.loadingHint}>
          {title.title}{title.year > 0 ? ` · ${title.year}` : ""}
          {isSeries ? ` · S${String(season).padStart(2, "0")}E${String(episode).padStart(2, "0")}` : ""}
          {" · "}{elapsed}s
        </p>

        <div className={styles.providerGrid} aria-label="Provider lookup progress">
          {PROVIDERS.map((provider) => {
            const state = providers[provider.id];
            const status: ProviderStatus = state?.status ?? "queued";
            return (
              <div
                key={provider.id}
                className={`${styles.providerChip} ${styles[status]}`}
                title={state?.error ?? (state?.latencyMs ? `${state.latencyMs} ms` : undefined)}
              >
                <span className={styles.providerDot} aria-hidden />
                <span className={styles.providerName}>{provider.label}</span>
                <span className={styles.providerState}>{statusText(state)}</span>
              </div>
            );
          })}
        </div>

        <p className={styles.loadingFoot}>
          {queriedCount > 0
            ? `Querying ${queriedCount} provider${queriedCount === 1 ? "" : "s"} in parallel…`
            : doneCount > 0
              ? `${doneCount} provider${doneCount === 1 ? "" : "s"} answered — merging sources…`
              : "Starting provider lookups…"}
          {" · slow providers time out around 10–12s"}
        </p>
      </div>
    );
  }

  return (
    <CustomPlayer
      key={requestKey}
      title={title}
      plan={plan}
      season={season}
      episode={episode}
    />
  );
}
