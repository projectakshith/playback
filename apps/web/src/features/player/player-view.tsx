"use client";

import { useEffect, useState } from "react";
import { Play } from "lucide-react";
import type { MediaTitle } from "@/features/catalog/types";
import { TitleScene } from "@/features/catalog/components/title-scene";
import sceneStyles from "@/features/catalog/components/title-scene.module.css";
import { CustomPlayer } from "./custom-player";
import type { PlaybackPlan } from "./types";

const API_BASE = (process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080").replace(/\/$/, "");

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

export function PlayerView({ title, related }: { title: MediaTitle; related: MediaTitle[] }) {
  const [active, setActive] = useState(false);
  const [plan, setPlan] = useState<PlaybackPlan | null>(null);

  useEffect(() => {
    if (!active || plan) return;
    let mounted = true;
    fetch(`${API_BASE}/api/playback/${encodeURIComponent(title.id)}`)
      .then((res) => (res.ok ? res.json() : fallbackPlan(title.id)))
      .then((data: PlaybackPlan) => {
        if (mounted) setPlan(data);
      })
      .catch(() => {
        if (mounted) setPlan(fallbackPlan(title.id));
      });
    return () => { mounted = false; };
  }, [active, plan, title.id]);

  if (active && plan) {
    return <CustomPlayer title={title} plan={plan} />;
  }

  return (
    <TitleScene
      title={title}
      related={related}
      backHref={`/title/${title.id}`}
      backLabel="Back to details"
      status="Ad-free custom HLS player · demo stream ready"
      playControl={
        <button
          type="button"
          className={sceneStyles.playButton}
          onClick={() => setActive(true)}
        >
          <Play size={16} strokeWidth={2} fill="currentColor" aria-hidden />
          <span>{active ? "Loading player…" : "Launch player"}</span>
        </button>
      }
    />
  );
}
