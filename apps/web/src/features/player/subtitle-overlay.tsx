"use client";

import type { CSSProperties } from "react";
import {
  subtitleFontFamily,
  subtitleTextShadow,
  type SubtitleStyle,
} from "./subtitle-style";

interface SubtitleOverlayProps {
  lines: string[];
  style: SubtitleStyle;
  controlsVisible: boolean;
}

export function SubtitleOverlay({ lines, style, controlsVisible }: SubtitleOverlayProps) {
  if (lines.length === 0) return null;

  const lift = style.bottomOffset + (controlsVisible ? 98 : 0);
  const bgAlpha = Math.round((style.bgOpacity / 100) * 255).toString(16).padStart(2, "0");

  const textStyle: CSSProperties = {
    fontFamily: subtitleFontFamily(style.font),
    fontSize: `clamp(${Math.max(13, Math.round(style.size * 0.68))}px, ${(style.size / 10.5).toFixed(2)}vw, ${style.size}px)`,
    fontWeight: style.weight,
    color: style.color,
    textShadow: style.background === "none" ? "none" : subtitleTextShadow(style.edge),
    lineHeight: 1.38,
    letterSpacing: style.font === "montserrat" ? "-0.01em" : "0.005em",
    whiteSpace: "pre-line",
    textAlign: "center",
    maxWidth: "min(82vw, 960px)",
    padding:
      style.background === "pill"
        ? "6px 16px"
        : style.background === "box"
          ? "6px 12px"
          : "0 4px",
    borderRadius:
      style.background === "pill"
        ? "999px"
        : style.background === "box"
          ? "6px"
          : "0",
    backgroundColor:
      style.background === "pill" || style.background === "box"
        ? `#08090d${bgAlpha}`
        : "transparent",
    boxDecorationBreak: "clone",
    WebkitBoxDecorationBreak: "clone",
    backdropFilter: style.background === "pill" ? "blur(10px)" : undefined,
  };

  return (
    <div
      style={{
        position: "absolute",
        inset: "auto 0 0 0",
        zIndex: 5,
        display: "flex",
        flexDirection: "column",
        alignItems: "center",
        gap: "4px",
        padding: "0 clamp(18px, 5vw, 64px)",
        pointerEvents: "none",
        transform: `translate3d(0, -${lift}px, 0)`,
        transition: "transform .28s var(--motion-ease), opacity .16s ease",
      }}
      aria-live="off"
    >
      {lines.map((line, index) => (
        <span key={index} style={textStyle}>
          {line}
        </span>
      ))}
    </div>
  );
}
