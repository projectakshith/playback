"use client";

import { useCallback, useEffect, useState } from "react";

export type SubtitleFont = "inter" | "montserrat" | "dmsans" | "serif" | "mono";
export type SubtitleBackground = "shadow" | "pill" | "box" | "none";
export type SubtitleEdge = "shadow" | "outline" | "none";
export type SubtitleWeight = 400 | 500 | 600 | 700;

export interface SubtitleStyle {
  font: SubtitleFont;
  size: number; // px on 1080p viewport, clamped responsively
  weight: SubtitleWeight;
  color: string;
  background: SubtitleBackground;
  bgOpacity: number; // 0..95
  edge: SubtitleEdge;
  bottomOffset: number; // px above bottom edge when controls are hidden
  delay: number; // seconds, negative shows earlier
}

const STORAGE_KEY = "playback.subtitleStyle.v2";

export const DEFAULT_SUBTITLE_STYLE: SubtitleStyle = {
  font: "montserrat",
  size: 15,
  weight: 600,
  color: "#f5f2eb",
  background: "shadow",
  bgOpacity: 60,
  edge: "shadow",
  bottomOffset: 34,
  delay: 0,
};

export const SUBTITLE_FONTS: { id: SubtitleFont; label: string; family: string }[] = [
  { id: "inter", label: "Inter", family: 'var(--font-inter), "Inter", system-ui, sans-serif' },
  { id: "montserrat", label: "Montserrat", family: 'var(--font-montserrat), "Montserrat", sans-serif' },
  { id: "dmsans", label: "DM Sans", family: 'var(--font-dm-sans), "DM Sans", sans-serif' },
  { id: "serif", label: "Serif", family: 'Georgia, "Times New Roman", serif' },
  { id: "mono", label: "Mono", family: 'ui-monospace, SFMono-Regular, Menlo, monospace' },
];

export const SUBTITLE_COLORS: { id: string; label: string }[] = [
  { id: "#f5f2eb", label: "Warm white" },
  { id: "#ffffff", label: "Pure white" },
  { id: "#f5d565", label: "Cinema yellow" },
  { id: "#9ce6ff", label: "Ice cyan" },
];

export const SUBTITLE_WEIGHTS: { value: SubtitleWeight; label: string }[] = [
  { value: 400, label: "Reg" },
  { value: 500, label: "Med" },
  { value: 600, label: "Semi" },
  { value: 700, label: "Bold" },
];

export const SUBTITLE_BACKGROUNDS: { id: SubtitleBackground; label: string }[] = [
  { id: "shadow", label: "Clean" },
  { id: "pill", label: "Pill" },
  { id: "box", label: "Box" },
  { id: "none", label: "Bare" },
];

export const SUBTITLE_EDGES: { id: SubtitleEdge; label: string }[] = [
  { id: "shadow", label: "Shadow" },
  { id: "outline", label: "Outline" },
  { id: "none", label: "None" },
];

export function subtitleFontFamily(font: SubtitleFont): string {
  return SUBTITLE_FONTS.find((f) => f.id === font)?.family ?? SUBTITLE_FONTS[0].family;
}

export function subtitleTextShadow(edge: SubtitleEdge): string {
  if (edge === "none") return "none";
  if (edge === "outline") {
    return [
      "-1.5px -1.5px 0 #000000f0",
      "1.5px -1.5px 0 #000000f0",
      "-1.5px 1.5px 0 #000000f0",
      "1.5px 1.5px 0 #000000f0",
      "0 2px 10px #000000b8",
    ].join(", ");
  }
  return "0 2px 14px #000000d9, 0 1px 3px #000000f0";
}

function readStored(): SubtitleStyle {
  if (typeof window === "undefined") return DEFAULT_SUBTITLE_STYLE;
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return DEFAULT_SUBTITLE_STYLE;
    const parsed = JSON.parse(raw) as Partial<SubtitleStyle>;
    return {
      ...DEFAULT_SUBTITLE_STYLE,
      ...parsed,
      size: typeof parsed.size === "number" ? Math.min(42, Math.max(14, parsed.size)) : DEFAULT_SUBTITLE_STYLE.size,
      bgOpacity: typeof parsed.bgOpacity === "number" ? Math.min(95, Math.max(0, parsed.bgOpacity)) : DEFAULT_SUBTITLE_STYLE.bgOpacity,
      bottomOffset: typeof parsed.bottomOffset === "number" ? Math.min(180, Math.max(0, parsed.bottomOffset)) : DEFAULT_SUBTITLE_STYLE.bottomOffset,
      delay: typeof parsed.delay === "number" ? Math.min(10, Math.max(-10, parsed.delay)) : DEFAULT_SUBTITLE_STYLE.delay,
    };
  } catch {
    return DEFAULT_SUBTITLE_STYLE;
  }
}

export function useSubtitleStyle() {
  const [style, setStyle] = useState<SubtitleStyle>(DEFAULT_SUBTITLE_STYLE);

  useEffect(() => {
    const raf = window.requestAnimationFrame(() => setStyle(readStored()));
    return () => window.cancelAnimationFrame(raf);
  }, []);

  const update = useCallback((patch: Partial<SubtitleStyle>) => {
    setStyle((current) => {
      const next = { ...current, ...patch };
      try {
        window.localStorage.setItem(STORAGE_KEY, JSON.stringify(next));
      } catch {
        // Ignore storage quota issues.
      }
      return next;
    });
  }, []);

  const reset = useCallback(() => {
    setStyle(DEFAULT_SUBTITLE_STYLE);
    try {
      window.localStorage.removeItem(STORAGE_KEY);
    } catch {
      // Ignore storage errors.
    }
  }, []);

  return { style, update, reset };
}

/** Strips HTML tags safely into plain display lines for React text rendering. */
export function normalizeCueText(raw: string): string {
  return raw
    .replace(/<br\s*\/?>/gi, "\n")
    .replace(/<[^>]+>/g, "")
    .replace(/&amp;/g, "&")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
    .replace(/&nbsp;/g, " ")
    .trim();
}
