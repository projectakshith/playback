"use client";

import type { CSSProperties } from "react";
import { RotateCcw } from "lucide-react";
import {
  SUBTITLE_BACKGROUNDS,
  SUBTITLE_COLORS,
  SUBTITLE_EDGES,
  SUBTITLE_FONTS,
  SUBTITLE_WEIGHTS,
  subtitleFontFamily,
  subtitleTextShadow,
  type SubtitleStyle,
} from "./subtitle-style";
import styles from "./subtitle-customizer.module.css";

interface SubtitleCustomizerProps {
  style: SubtitleStyle;
  onChange: (patch: Partial<SubtitleStyle>) => void;
  onReset: () => void;
}

export function SubtitleCustomizer({ style, onChange, onReset }: SubtitleCustomizerProps) {
  const bgAlpha = Math.round((style.bgOpacity / 100) * 255).toString(16).padStart(2, "0");
  const previewStyle: CSSProperties = {
    fontFamily: subtitleFontFamily(style.font),
    fontSize: `${Math.min(20, Math.max(12, Math.round(style.size * 0.72)))}px`,
    fontWeight: style.weight,
    color: style.color,
    textShadow: style.background === "none" ? "none" : subtitleTextShadow(style.edge),
    padding: style.background === "pill" ? "4px 12px" : style.background === "box" ? "4px 9px" : "0 2px",
    borderRadius: style.background === "pill" ? "999px" : style.background === "box" ? "5px" : "0",
    backgroundColor:
      style.background === "pill" || style.background === "box" ? `#08090d${bgAlpha}` : "transparent",
  };

  return (
    <div className={styles.root}>
      <div className={styles.preview} aria-hidden="true">
        <span style={previewStyle}>We live on the same floor.</span>
      </div>

      <div className={styles.group}>
        <span className={styles.label}>Font</span>
        <div className={styles.grid}>
          {SUBTITLE_FONTS.map((font) => (
            <button
              key={font.id}
              type="button"
              className={`${styles.chip} ${style.font === font.id ? styles.chipActive : ""}`}
              style={{ fontFamily: font.family }}
              onClick={() => onChange({ font: font.id })}
            >
              {font.label}
            </button>
          ))}
        </div>
      </div>

      <div className={styles.bentoRow}>
        <div className={styles.group}>
          <div className={styles.head}>
            <span className={styles.label}>Size</span>
            <em>{style.size}px</em>
          </div>
          <input
            type="range"
            min={14}
            max={40}
            step={1}
            value={style.size}
            aria-label="Subtitle size"
            onChange={(e) => onChange({ size: Number(e.target.value) })}
          />
        </div>

        <div className={styles.group}>
          <div className={styles.head}>
            <span className={styles.label}>Position</span>
            <em>{style.bottomOffset}px</em>
          </div>
          <input
            type="range"
            min={8}
            max={160}
            step={4}
            value={style.bottomOffset}
            aria-label="Subtitle bottom position"
            onChange={(e) => onChange({ bottomOffset: Number(e.target.value) })}
          />
        </div>
      </div>

      <div className={styles.bentoRow}>
        <div className={styles.group}>
          <span className={styles.label}>Weight</span>
          <div className={styles.segmented}>
            {SUBTITLE_WEIGHTS.map((w) => (
              <button
                key={w.value}
                type="button"
                className={`${styles.seg} ${style.weight === w.value ? styles.segActive : ""}`}
                onClick={() => onChange({ weight: w.value })}
              >
                {w.label}
              </button>
            ))}
          </div>
        </div>

        <div className={styles.group}>
          <span className={styles.label}>Color</span>
          <div className={styles.swatches}>
            {SUBTITLE_COLORS.map((c) => (
              <button
                key={c.id}
                type="button"
                aria-label={c.label}
                aria-pressed={style.color === c.id}
                className={`${styles.swatch} ${style.color === c.id ? styles.swatchActive : ""}`}
                style={{ backgroundColor: c.id }}
                onClick={() => onChange({ color: c.id })}
              />
            ))}
          </div>
        </div>
      </div>

      <div className={styles.bentoRow}>
        <div className={styles.group}>
          <span className={styles.label}>Backdrop</span>
          <div className={styles.segmented}>
            {SUBTITLE_BACKGROUNDS.map((bg) => (
              <button
                key={bg.id}
                type="button"
                className={`${styles.seg} ${style.background === bg.id ? styles.segActive : ""}`}
                onClick={() => onChange({ background: bg.id })}
              >
                {bg.label}
              </button>
            ))}
          </div>
        </div>

        <div className={styles.group}>
          <span className={styles.label}>Edge</span>
          <div className={styles.segmented}>
            {SUBTITLE_EDGES.map((edge) => (
              <button
                key={edge.id}
                type="button"
                className={`${styles.seg} ${style.edge === edge.id ? styles.segActive : ""}`}
                onClick={() => onChange({ edge: edge.id })}
              >
                {edge.label}
              </button>
            ))}
          </div>
        </div>
      </div>

      {(style.background === "pill" || style.background === "box") && (
        <div className={styles.group}>
          <div className={styles.head}>
            <span className={styles.label}>Backdrop opacity</span>
            <em>{style.bgOpacity}%</em>
          </div>
          <input
            type="range"
            min={0}
            max={95}
            step={5}
            value={style.bgOpacity}
            aria-label="Subtitle background opacity"
            onChange={(e) => onChange({ bgOpacity: Number(e.target.value) })}
          />
        </div>
      )}

      <div className={styles.footerRow}>
        <div className={styles.timing}>
          <span className={styles.label}>Timing</span>
          <div className={styles.timingBtns}>
            <button type="button" onClick={() => onChange({ delay: Number((style.delay - 0.25).toFixed(2)) })}>−0.25s</button>
            <em>{style.delay === 0 ? "0.00s" : `${style.delay > 0 ? "+" : ""}${style.delay.toFixed(2)}s`}</em>
            <button type="button" onClick={() => onChange({ delay: Number((style.delay + 0.25).toFixed(2)) })}>+0.25s</button>
          </div>
        </div>

        <button type="button" className={styles.resetBtn} onClick={onReset} aria-label="Reset subtitle style">
          <RotateCcw size={12} aria-hidden />
          <span>Reset</span>
        </button>
      </div>
    </div>
  );
}
