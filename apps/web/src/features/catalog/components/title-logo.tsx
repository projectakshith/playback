"use client";

import Image from "next/image";
import { useEffect, useRef, useState, ViewTransition } from "react";
import { filmOpenTransition } from "@/components/motion/tokens";
import type { MediaTitle } from "../types";
import styles from "./title-logo.module.css";

interface TitleLogoProps {
  title: MediaTitle;
  className?: string;
  priority?: boolean;
  onReady?: () => void;
}

export function TitleLogo({ title, className = "", priority = true, onReady }: TitleLogoProps) {
  const imgRef = useRef<HTMLImageElement>(null);
  const [loadedSrc, setLoadedSrc] = useState<string | null>(null);
  const [failedSrc, setFailedSrc] = useState<string | null>(null);
  const src = title.logo?.src ?? "";
  const showImage = Boolean(title.logo && src && failedSrc !== src);
  const isReady = !showImage || loadedSrc === src;

  useEffect(() => {
    if (!showImage) return;
    const node = imgRef.current;
    if (!node || !node.complete || node.naturalWidth === 0) return;
    const raf = window.requestAnimationFrame(() => {
      setLoadedSrc(src);
      onReady?.();
    });
    return () => window.cancelAnimationFrame(raf);
  }, [showImage, src, onReady]);

  return (
    <ViewTransition
      name={`film-logo-${title.id}`}
      share={{ [filmOpenTransition]: "film-logo", default: "none" }}
      default="none"
    >
      <h1 className={`${styles.title} ${className}`}>
        {showImage && title.logo ? (
          <Image
            ref={imgRef}
            src={title.logo.src}
            alt={title.title}
            width={title.logo.width}
            height={title.logo.height}
            unoptimized
            priority={priority}
            loading={priority ? undefined : "lazy"}
            fetchPriority={priority ? "high" : "low"}
            decoding="async"
            onLoad={() => {
              setLoadedSrc(src);
              onReady?.();
            }}
            onError={() => {
              setFailedSrc(src);
              onReady?.();
            }}
            className={`${styles.logo} ${isReady ? styles.logoReady : styles.logoPending}`}
          />
        ) : title.title}
      </h1>
    </ViewTransition>
  );
}
