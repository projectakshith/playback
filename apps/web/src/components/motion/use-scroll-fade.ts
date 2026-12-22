"use client";

import { useCallback, useEffect, useState, type CSSProperties, type RefObject } from "react";

export function useScrollFade(ref: RefObject<HTMLElement | null>, resetKey?: string) {
  const [edges, setEdges] = useState({ left: false, right: false });

  const measure = useCallback(() => {
    const el = ref.current;
    if (!el) return;
    const left = el.scrollLeft > 4;
    const right = el.scrollLeft + el.clientWidth < el.scrollWidth - 4;
    setEdges((prev) => (prev.left === left && prev.right === right ? prev : { left, right }));
  }, [ref]);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;

    const frame = requestAnimationFrame(measure);
    el.addEventListener("scroll", measure, { passive: true });
    window.addEventListener("resize", measure, { passive: true });
    return () => {
      cancelAnimationFrame(frame);
      el.removeEventListener("scroll", measure);
      window.removeEventListener("resize", measure);
    };
  }, [ref, measure, resetKey]);

  const leftStop = edges.left ? "transparent 0px, #000 72px" : "#000 0px";
  const rightStop = edges.right ? "#000 calc(100% - 72px), transparent 100%" : "#000 100%";
  const gradient = `linear-gradient(90deg, ${leftStop}, ${rightStop})`;

  const maskStyle: CSSProperties = edges.left || edges.right
    ? { maskImage: gradient, WebkitMaskImage: gradient }
    : {};

  return { canLeft: edges.left, canRight: edges.right, maskStyle };
}
