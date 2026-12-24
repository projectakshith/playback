export type ProviderStatus = "queued" | "querying" | "ok" | "empty" | "error" | "skipped";

export interface ProviderProgress {
  status: ProviderStatus;
  sources?: number;
  latencyMs?: number;
  error?: string;
}

export const PLAYBACK_PROVIDERS: { id: string; label: string; anime?: boolean }[] = [
  { id: "anilight", label: "AniLight", anime: true },
  { id: "anikoto", label: "Anikoto", anime: true },
  { id: "anidap", label: "AniDap", anime: true },
  { id: "debrid", label: "Debrid" },
  { id: "punkflix", label: "Punkflix" },
  { id: "cyneva", label: "Cyneva" },
  { id: "kaizoku", label: "Kaizoku" },
  { id: "playapi", label: "PlayAPI" },
  { id: "movenerds", label: "Movenerds" },
  { id: "novahd", label: "NovaHD" },
  { id: "movix", label: "Movix" },
  { id: "rivo", label: "Rivo" },
  { id: "yenime", label: "YeniMe" },
  { id: "flikhub", label: "FlikHub" },
];

export function providerStatusText(progress: ProviderProgress | undefined): string {
  switch (progress?.status) {
    case "ok":
      return `${progress.sources ?? 0} source${progress.sources === 1 ? "" : "s"}`;
    case "empty":
      return "no sources";
    case "error":
      return "failed";
    case "skipped":
      return "cooling down";
    case "querying":
      return "querying…";
    default:
      return "waiting";
  }
}
