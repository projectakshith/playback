"use client";

import { useCallback, useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import type { NextEpisode } from "./next-episode";
import type { MediaTitle } from "@/features/catalog/types";
import { CustomPlayer } from "./custom-player";
import {
  buildPlaybackKey,
  getCachedPlaybackPlan,
  getOrStartPlaybackSession,
} from "./playback-cache";
import type { PlaybackPlan } from "./types";
import type { ProviderProgress } from "./providers";

interface PlayerViewProps {
  title: MediaTitle;
  related?: MediaTitle[];
  season?: number;
  episode?: number;
  runtimeMinutes?: number;
  nextEpisode?: NextEpisode | null;
}

export function PlayerView({ title, season = 1, episode = 1, runtimeMinutes = 0, nextEpisode }: PlayerViewProps) {
  const router = useRouter();
  const playNext = useCallback(() => { if (nextEpisode) router.push(`/watch/${encodeURIComponent(title.id)}?season=${nextEpisode.season}&episode=${nextEpisode.episode}`); }, [router, title.id, nextEpisode]);
  const requestKey = buildPlaybackKey(title.id, season, episode);
  const isSeries = title.kind === "series" || title.id.startsWith("tv-");

  const [loaded, setLoaded] = useState<{ key: string; plan: PlaybackPlan } | null>(() => {
    const cached = getCachedPlaybackPlan(requestKey);
    return cached ? { key: requestKey, plan: cached } : null;
  });
  const [progressState, setProgressState] = useState<{ key: string; providers: Record<string, ProviderProgress> }>({
    key: "",
    providers: {},
  });
  const [elapsedState, setElapsedState] = useState<{ key: string; seconds: number }>({ key: "", seconds: 0 });

  const plan = loaded?.key === requestKey ? loaded.plan : null;
  const providers = progressState.key === requestKey ? progressState.providers : {};
  const elapsed = elapsedState.key === requestKey ? elapsedState.seconds : 0;

  useEffect(() => {
    if (plan !== null) return;
    const started = Date.now();
    const timer = window.setInterval(() => {
      setElapsedState({ key: requestKey, seconds: Math.floor((Date.now() - started) / 1000) });
    }, 1000);
    return () => window.clearInterval(timer);
  }, [requestKey, plan]);

  useEffect(() => {
    const cached = getCachedPlaybackPlan(requestKey);
    if (cached) {
      const raf = window.requestAnimationFrame(() => {
        setLoaded({ key: requestKey, plan: cached });
      });
      return () => window.cancelAnimationFrame(raf);
    }

    const session = getOrStartPlaybackSession({
      id: title.id,
      title: title.title,
      year: title.year,
      isSeries,
      season,
      episode,
    });

    const listener = (snap: { providers: Record<string, ProviderProgress>; plan: PlaybackPlan | null; done: boolean }) => {
      setProgressState({ key: requestKey, providers: snap.providers });
      if (snap.done && snap.plan) {
        setLoaded({ key: requestKey, plan: snap.plan });
      }
    };

    // Hydrate immediately with any provider updates collected during speculative prefetch.
    const raf = window.requestAnimationFrame(() => {
      listener(session);
    });
    session.listeners.add(listener);

    return () => {
      window.cancelAnimationFrame(raf);
      session.listeners.delete(listener);
    };
  }, [title.id, title.title, title.year, isSeries, season, episode, requestKey]);

  return (
    <CustomPlayer
      key={requestKey}
      title={title}
      plan={plan}
      season={season}
      episode={episode}
      providerProgress={providers}
      resolveElapsed={elapsed}
      expectedRuntimeMinutes={runtimeMinutes}
      nextEpisode={nextEpisode ?? undefined}
      onPlayNext={playNext}
    />
  );
}
