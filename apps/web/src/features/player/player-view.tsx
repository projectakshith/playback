"use client";

import Image from "next/image";
import Link from "next/link";
import { ArrowLeft, Play } from "lucide-react";
import { useState } from "react";
import type { MediaTitle } from "@/features/catalog/types";
import action from "@/components/ui/action.module.css";
import styles from "./player-view.module.css";

const sampleVideo = "https://media.w3.org/2010/05/sintel/trailer.mp4";

export function PlayerView({ title }: { title: MediaTitle }) {
  const [preview, setPreview] = useState(false);

  return (
    <main className={`page-shell ${styles.page}`}>
      <Link href={`/title/${title.id}`} className={styles.back}><ArrowLeft size={17} aria-hidden /> Back to details</Link>
      <h1>{title.title}</h1>
      <div className={styles.player}>
        {preview ? (
          <video
            src={sampleVideo}
            controls
            autoPlay
            playsInline
            aria-label="Sintel sample video for testing the Playback interface"
          />
        ) : (
          <>
            <Image src={title.artwork} alt="" fill unoptimized sizes="100vw" style={{ objectPosition: title.artworkPosition }} />
            <div className={styles.shade} />
            <div className={styles.message}>
              <h2>No playback source connected</h2>
              <p>Watch a sample clip to try the player.</p>
              <button type="button" className={`${action.button} ${action.primary}`} onClick={() => setPreview(true)}><Play size={17} fill="currentColor" aria-hidden /> Player preview</button>
            </div>
          </>
        )}
      </div>
      {preview && <p className={styles.caption}>Sample video: Sintel trailer by Blender Foundation.</p>}
    </main>
  );
}
