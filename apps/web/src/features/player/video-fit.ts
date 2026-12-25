export interface VideoBars {
  /** Fraction of frame height occupied by a bar at each edge. */
  top: number;
  bottom: number;
  left: number;
  right: number;
}

export interface ZoomFillTransform {
  scale: number;
  translateX: number;
  translateY: number;
}

export const NO_VIDEO_BARS: VideoBars = { top: 0, bottom: 0, left: 0, right: 0 };

const DARK_CHANNEL_MAX = 20;
const BAR_ROW_DARK_RATIO = 0.985;
const MAX_EDGE_BAR = 0.24;

export function videoAspect(width: number, height: number): number {
  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) return 0;
  return width / height;
}

export function aspectRatioLabel(width: number, height: number): string {
  const ratio = videoAspect(width, height);
  if (ratio <= 0) return "—";
  return `${ratio.toFixed(2)}:1`;
}

export function hasBakedBars(bars: VideoBars | null | undefined): boolean {
  if (!bars) return false;
  return bars.top + bars.bottom + bars.left + bars.right > 0.002;
}

function isDarkPixel(data: Uint8ClampedArray, index: number): boolean {
  return data[index] <= DARK_CHANNEL_MAX && data[index + 1] <= DARK_CHANNEL_MAX && data[index + 2] <= DARK_CHANNEL_MAX;
}

function rowIsDark(data: Uint8ClampedArray, width: number, y: number, xStart: number, xEnd: number): boolean {
  let dark = 0;
  let total = 0;
  for (let x = xStart; x < xEnd; x += 1) {
    const index = (y * width + x) * 4;
    total += 1;
    if (isDarkPixel(data, index)) dark += 1;
  }
  return total > 0 && dark / total >= BAR_ROW_DARK_RATIO;
}

function columnIsDark(data: Uint8ClampedArray, width: number, x: number, yStart: number, yEnd: number): boolean {
  let dark = 0;
  let total = 0;
  for (let y = yStart; y < yEnd; y += 1) {
    const index = (y * width + x) * 4;
    total += 1;
    if (isDarkPixel(data, index)) dark += 1;
  }
  return total > 0 && dark / total >= BAR_ROW_DARK_RATIO;
}

function regionMeanLuminance(data: Uint8ClampedArray, width: number, xStart: number, xEnd: number, yStart: number, yEnd: number): number {
  let total = 0;
  let sum = 0;
  for (let y = yStart; y < yEnd; y += 1) {
    for (let x = xStart; x < xEnd; x += 1) {
      const index = (y * width + x) * 4;
      total += 1;
      sum += 0.2126 * data[index] + 0.7152 * data[index + 1] + 0.0722 * data[index + 2];
    }
  }
  return total > 0 ? sum / total : 0;
}

/**
 * Detects black bars baked into the video frame itself (for example a 2.39:1
 * picture letterboxed inside a 1920x1080 encode). Pure function over RGBA
 * pixels sampled on a small canvas so it can be exercised independently.
 * Returns null when the frame is too dark to trust (for example a fade).
 */
export function detectBakedBars(data: Uint8ClampedArray, width: number, height: number): VideoBars | null {
  if (width < 8 || height < 8 || data.length < width * height * 4) return null;
  const sampleXStart = Math.floor(width * 0.1);
  const sampleXEnd = Math.ceil(width * 0.9);
  const maxRows = Math.floor(height * MAX_EDGE_BAR);

  let top = 0;
  while (top < maxRows && rowIsDark(data, width, top, sampleXStart, sampleXEnd)) top += 1;
  let bottom = 0;
  while (bottom < maxRows && rowIsDark(data, width, height - 1 - bottom, sampleXStart, sampleXEnd)) bottom += 1;
  if (top + bottom >= height * 0.45) return null;

  const activeYStart = top;
  const activeYEnd = height - bottom;
  if (activeYEnd - activeYStart < 4) return null;

  const maxColumns = Math.floor(width * MAX_EDGE_BAR);
  let left = 0;
  const columnYStart = activeYStart + Math.floor((activeYEnd - activeYStart) * 0.05);
  const columnYEnd = activeYEnd - Math.floor((activeYEnd - activeYStart) * 0.05);
  while (left < maxColumns && columnIsDark(data, width, left, columnYStart, columnYEnd)) left += 1;
  let right = 0;
  while (right < maxColumns && columnIsDark(data, width, width - 1 - right, columnYStart, columnYEnd)) right += 1;
  if (left + right >= width * 0.45) return null;

  const contentXStart = left;
  const contentXEnd = width - right;
  const contentYStart = top;
  const contentYEnd = height - bottom;
  if (contentXEnd - contentXStart < 4 || contentYEnd - contentYStart < 4) return null;
  // Ignore fade-to-black frames; wait for a visible picture before trusting
  // edge darkness as baked-in bars.
  if (regionMeanLuminance(data, width, contentXStart, contentXEnd, contentYStart, contentYEnd) < 8) return null;

  return {
    top: top / height,
    bottom: bottom / height,
    left: left / width,
    right: right / width,
  };
}

/** Samples the current video frame onto a small 2D canvas and detects baked bars. */
export function sampleVideoBars(video: HTMLVideoElement): VideoBars | null {
  if (typeof document === "undefined" || !video.videoWidth || !video.videoHeight || video.readyState < 2) return null;
  const sampleWidth = 192;
  const sampleHeight = Math.max(24, Math.round(sampleWidth * video.videoHeight / video.videoWidth));
  const canvas = document.createElement("canvas");
  canvas.width = sampleWidth;
  canvas.height = sampleHeight;
  const context = canvas.getContext("2d", { willReadFrequently: true });
  if (!context) return null;
  try {
    context.drawImage(video, 0, 0, sampleWidth, sampleHeight);
    const frame = context.getImageData(0, 0, sampleWidth, sampleHeight);
    return detectBakedBars(frame.data, sampleWidth, sampleHeight);
  } catch {
    // Cross-origin-tainted canvas or transient decode failure; retry later.
    return null;
  }
}

/** Keeps the smallest valid edge bars seen across samples so dark scenes cannot over-trim. */
export function mergeVideoBars(previous: VideoBars | null, next: VideoBars): VideoBars {
  if (!previous) return { ...next };
  return {
    top: Math.min(previous.top, next.top),
    bottom: Math.min(previous.bottom, next.bottom),
    left: Math.min(previous.left, next.left),
    right: Math.min(previous.right, next.right),
  };
}

export function barsAreEqual(a: VideoBars | null, b: VideoBars | null): boolean {
  if (!a || !b) return a === b;
  const epsilon = 0.0015;
  return (
    Math.abs(a.top - b.top) <= epsilon &&
    Math.abs(a.bottom - b.bottom) <= epsilon &&
    Math.abs(a.left - b.left) <= epsilon &&
    Math.abs(a.right - b.right) <= epsilon
  );
}

/**
 * Extra CSS transform for zoom-to-fill when the source frame has baked-in
 * bars. With object-fit: cover the frame already covers the viewport; this
 * additional scale (and center correction for asymmetric bars) makes the
 * visible picture area cover the viewport too.
 */
export function computeZoomFillTransform(
  frameWidth: number,
  frameHeight: number,
  viewportWidth: number,
  viewportHeight: number,
  bars: VideoBars,
): ZoomFillTransform | null {
  if (frameWidth <= 0 || frameHeight <= 0 || viewportWidth <= 0 || viewportHeight <= 0) return null;
  if (!hasBakedBars(bars)) return null;
  const activeWidthFraction = Math.max(0.05, 1 - bars.left - bars.right);
  const activeHeightFraction = Math.max(0.05, 1 - bars.top - bars.bottom);
  const viewportAspect = viewportWidth / viewportHeight;
  const frameAspect = frameWidth / frameHeight;
  const baseScale = viewportAspect >= frameAspect
    ? viewportWidth / frameWidth
    : viewportHeight / frameHeight;
  const activeWidth = frameWidth * activeWidthFraction * baseScale;
  const activeHeight = frameHeight * activeHeightFraction * baseScale;
  const scale = Math.max(viewportWidth / activeWidth, viewportHeight / activeHeight);
  if (!Number.isFinite(scale) || scale <= 1) return null;
  const offsetX = baseScale * frameWidth * (bars.left - bars.right) / 2;
  const offsetY = baseScale * frameHeight * (bars.top - bars.bottom) / 2;
  return {
    scale,
    translateX: -offsetX * scale,
    translateY: -offsetY * scale,
  };
}

export function formatBarsSummary(bars: VideoBars | null): string {
  if (!bars) return "Checking…";
  if (!hasBakedBars(bars)) return "None in source frame";
  const parts: string[] = [];
  const vertical = bars.top + bars.bottom;
  const horizontal = bars.left + bars.right;
  if (vertical > 0.002) parts.push(`top/bottom ${Math.round(vertical * 100)}% total`);
  if (horizontal > 0.002) parts.push(`left/right ${Math.round(horizontal * 100)}% total`);
  return `${parts.join(" · ")} baked in`;
}
