"use client";

import { useEffect, useRef } from "react";
import { usePathname } from "next/navigation";
import Lenis from "lenis";
import { gsap, motionEase, prefersReducedMotion, ScrollTrigger } from "./gsap";

export function SmoothScroll() {
  const pathname = usePathname();
  const instance = useRef<Lenis | null>(null);

  useEffect(() => {
    const reducedMotion = prefersReducedMotion();
    const lenis = new Lenis({
      autoRaf: false,
      duration: 0.78,
      easing: gsap.parseEase(motionEase),
      smoothWheel: !reducedMotion,
      syncTouch: false,
      anchors: !reducedMotion,
      stopInertiaOnNavigate: true,
    });

    instance.current = lenis;
    lenis.on("scroll", ScrollTrigger.update);

    const update = (time: number) => lenis.raf(time * 1000);
    gsap.ticker.add(update);
    gsap.ticker.lagSmoothing(0);

    return () => {
      gsap.ticker.remove(update);
      lenis.off("scroll", ScrollTrigger.update);
      lenis.destroy();
      instance.current = null;
    };
  }, []);

  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      instance.current?.resize();
      ScrollTrigger.refresh();
    });
    return () => cancelAnimationFrame(frame);
  }, [pathname]);

  return null;
}
