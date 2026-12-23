"use client";

import type { CSSProperties } from "react";
import { Minus, Plus, RotateCcw } from "lucide-react";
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

function pctStyle(value: number, min: number, max: number): CSSProperties {
  const pct = Math.max(0, Math.min(100, ((value - min) / (max - min)) * 100));
  return { ["--pct" as string]: `${pct}%` };
}

export function SubtitleCustomizer({ style, onChange, onReset }: SubtitleCustomizerProps) {
  const bgAlpha = Math.round((style.bgOpacity / 100) * 255).toString(16).padStart(2, "0");
  const previewStyle: CSSProperties = {
    fontFamily: subtitleFontFamily(style.font),
    fontSize: `${Math.min(19, Math.max(12, Math.round(style.size * 0.72)))}px`,
    fontWeight: style.weight,
    color: style.color,
    textShadow: style.background === "none" ? "none" : subtitleTextShadow(style.edge),
    padding: style.background === "pill" ? "4px 12px" : style.background === "box" ? "4px 9px" : "0 2px",
    borderRadius: style.background === "pill" ? "999px" : style.background === "box" ? "5px" : "0",
    backgroundColor:
      style.background === "pill" || style.background === "box" ? `#141414${bgAlpha}` : "transparent",
  };

  return (
    <div className={styles.root}>
      <div className={styles.preview} aria-hidden="true">
        <span style={previewStyle}>We live on the same floor.</span>
      </div>

      <div className={styles.fontBlock}>
        <span className={styles.label}>Font</span>
        <div className={styles.fontRow}>
          {SUBTITLE_FONTS.map((font) => (
            <button
              key={font.id}
              type="button"
              className={`${styles.opt} ${style.font === font.id ? styles.optActive : ""}`}
              style={{ fontFamily: font.family }}
              onClick={() => onChange({ font: font.id })}
            >
              {font.label}
            </button>
          ))}
        </div>
      </div>

      <div className={styles.divider} />

      <div className={styles.sliderBlock}>
        <div className={styles.sliderHead}>
          <span className={styles.label}>Size</span>
          <em>{style.size}px</em>
        </div>
        <input
          type="range"
          min={14}
          max={40}
          step={1}
          value={style.size}
          style={pctStyle(style.size, 14, 40)}
          className={styles.slider}
          aria-label="Subtitle size"
          onChange={(e) => onChange({ size: Number(e.target.value) })}
        />
      </div>

      <div className={styles.sliderBlock}>
        <div className={styles.sliderHead}>
          <span className={styles.label}>Position</span>
          <em>{style.bottomOffset}px</em>
        </div>
        <input
          type="range"
          min={8}
          max={160}
          step={4}
          value={style.bottomOffset}
          style={pctStyle(style.bottomOffset, 8, 160)}
          className={styles.slider}
          aria-label="Subtitle bottom position"
          onChange={(e) => onChange({ bottomOffset: Number(e.target.value) })}
        />
      </div>

      {(style.background === "pill" || style.background === "box") && (
        <div className={styles.sliderBlock}>
          <div className={styles.sliderHead}>
            <span className={styles.label}>Opacity</span>
            <em>{style.bgOpacity}%</em>
          </div>
          <input
            type="range"
            min={0}
            max={95}
            step={5}
            value={style.bgOpacity}
            style={pctStyle(style.bgOpacity, 0, 95)}
            className={styles.slider}
            aria-label="Subtitle background opacity"
            onChange={(e) => onChange({ bgOpacity: Number(e.target.value) })}
          />
        </div>
      )}

      <div className={styles.divider} />

      <div className={styles.row}>
        <span className={styles.label}>Weight</span>
        <div className={styles.opts}>
          {SUBTITLE_WEIGHTS.map((w) => (
            <button
              key={w.value}
              type="button"
              className={`${styles.opt} ${style.weight === w.value ? styles.optActive : ""}`}
              onClick={() => onChange({ weight: w.value })}
            >
              {w.label}
            </button>
          ))}
        </div>
      </div>

      <div className={styles.row}>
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

      <div className={styles.row}>
        <span className={styles.label}>Backdrop</span>
        <div className={styles.opts}>
          {SUBTITLE_BACKGROUNDS.map((bg) => (
            <button
              key={bg.id}
              type="button"
              className={`${styles.opt} ${style.background === bg.id ? styles.optActive : ""}`}
              onClick={() => onChange({ background: bg.id })}
            >
              {bg.label}
            </button>
          ))}
        </div>
      </div>

      <div className={styles.row}>
        <span className={styles.label}>Edge</span>
        <div className={styles.opts}>
          {SUBTITLE_EDGES.map((edge) => (
            <button
              key={edge.id}
              type="button"
              className={`${styles.opt} ${style.edge === edge.id ? styles.optActive : ""}`}
              onClick={() => onChange({ edge: edge.id })}
            >
              {edge.label}
            </button>
          ))}
        </div>
      </div>

      <div className={styles.divider} />

      <div className={styles.syncBlock}>
        <div className={styles.sliderHead}>
          <span className={styles.label}>Sync</span>
          <div className={styles.syncMeta}>
            <span className={styles.syncState}>
              {style.delay === 0
                ? "In sync"
                : `${Math.abs(style.delay).toFixed(2)}s ${style.delay < 0 ? "earlier" : "later"}`}
            </span>
            <div className={styles.stepper}>
              <button
                type="button"
                aria-label="Show subtitles 0.25 seconds earlier"
                onClick={() => onChange({ delay: Math.max(-10, Number((style.delay - 0.25).toFixed(2))) })}
              >
                <Minus size={11} aria-hidden />
              </button>
              <button
                type="button"
                aria-label="Show subtitles 0.25 seconds later"
                onClick={() => onChange({ delay: Math.min(10, Number((style.delay + 0.25).toFixed(2))) })}
              >
                <Plus size={11} aria-hidden />
              </button>
            </div>
          </div>
        </div>

        <div className={styles.syncTrackWrap}>
          <div className={styles.syncTrackBase} aria-hidden="true">
            <span
              className={styles.syncFill}
              style={{
                left: style.delay < 0 ? `${50 + (style.delay / 10) * 50}%` : "50%",
                width: `${(Math.abs(style.delay) / 10) * 50}%`,
              }}
            />
            <span className={styles.syncCenterTick} />
          </div>
          <input
            type="range"
            min={-10}
            max={10}
            step={0.25}
            value={style.delay}
            className={styles.syncSlider}
            aria-label="Subtitle sync delay in seconds"
            onChange={(e) => onChange({ delay: Number(e.target.value) })}
          />
        </div>

        <div className={styles.syncEnds}>
          <button
            type="button"
            className={style.delay < 0 ? styles.syncEndActive : ""}
            onClick={() => onChange({ delay: Math.max(-10, Number((style.delay - 0.5).toFixed(2))) })}
          >
            Heard audio first
          </button>
          <button
            type="button"
            className={styles.syncZeroBtn}
            onClick={() => onChange({ delay: 0 })}
          >
            0s
          </button>
          <button
            type="button"
            className={style.delay > 0 ? styles.syncEndActive : ""}
            onClick={() => onChange({ delay: Math.min(10, Number((style.delay + 0.5).toFixed(2))) })}
          >
            Saw text first
          </button>
        </div>
      </div>

      <div className={styles.footer}>
        <button type="button" className={styles.resetBtn} onClick={onReset} aria-label="Reset subtitle style">
          <RotateCcw size={11} aria-hidden />
          <span>Reset style</span>
        </button>
      </div>
    </div>
  );
}
