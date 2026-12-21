"use client";

import { Check, Plus } from "lucide-react";
import { toggleWatchlist, useWatchlist } from "./watchlist-store";
import styles from "@/components/ui/action.module.css";

interface WatchlistButtonProps {
  titleId: string;
  compact?: boolean;
}

export function WatchlistButton({ titleId, compact = false }: WatchlistButtonProps) {
  const saved = useWatchlist().includes(titleId);
  const Icon = saved ? Check : Plus;
  const label = saved ? "Remove from my list" : "Add to my list";

  return (
    <button
      type="button"
      aria-label={label}
      aria-pressed={saved}
      title={label}
      onClick={() => toggleWatchlist(titleId)}
      className={[styles.button, styles.secondary, compact ? styles.icon : ""].join(" ")}
    >
      <Icon size={19} strokeWidth={2} aria-hidden />
      {!compact && (saved ? "In my list" : "My list")}
    </button>
  );
}
