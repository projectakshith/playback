"use client";

import { Play, X } from "lucide-react";
import { useState } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import { TitleScene } from "@/features/catalog/components/title-scene";
import sceneStyles from "@/features/catalog/components/title-scene.module.css";
import styles from "./player-view.module.css";

const sampleVideo = "https://media.w3.org/2010/05/sintel/trailer.mp4";

export function PlayerView({ title, related }: { title: MediaTitle; related: MediaTitle[] }) {
  const [preview, setPreview] = useState(false);

  if (preview) {
    return (
      <main className={styles.preview}>
        <div className={styles.toolbar}>
          <button type="button" className={styles.close} onClick={() => setPreview(false)}>
            <X size={17} strokeWidth={1.7} aria-hidden /> Close preview
          </button>
          <span className={styles.caption}>Sintel · sample clip</span>
        </div>
        <div className={styles.video}>
          <video
            src={sampleVideo}
            controls
            autoPlay
            playsInline
            aria-label="Sintel sample video for testing the Playback interface"
          />
        </div>
      </main>
    );
  }

  return (
    <TitleScene
      title={title}
      related={related}
      backHref={`/title/${title.id}`}
      backLabel="Back to details"
      playLabel="Player preview"
      status="No playback source connected"
      playControl={
        <button
          type="button"
          className={sceneStyles.playButton}
          aria-label="Player preview"
          onClick={() => setPreview(true)}
        >
          <Play size={29} strokeWidth={1.5} fill="currentColor" aria-hidden />
        </button>
      }
    />
  );
}
