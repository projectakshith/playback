"use client";

import { useCallback, useEffect, useState } from "react";

export function usePlayerToggle(name: string, initial: boolean) {
  const key = `playback:player:${name}`;
  const [value, setValue] = useState(initial);
  useEffect(() => {
    const frame = window.requestAnimationFrame(() => {
      try {
        const stored = window.localStorage.getItem(key);
        if (stored !== null) setValue(stored === "true");
      } catch { /* use the default */ }
    });
    return () => window.cancelAnimationFrame(frame);
  }, [key]);
  const toggle = useCallback(() => {
    const next = !value;
    setValue(next);
    try { window.localStorage.setItem(key, String(next)); } catch { /* continue in memory */ }
  }, [key, value]);
  return [value, toggle] as const;
}
