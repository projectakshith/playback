"use client";

import type { ReactNode } from "react";
import { useRef } from "react";
import { usePathname } from "next/navigation";
import { gsap, isOpeningFilm, motionEase, prefersReducedMotion, useGSAP } from "./gsap";
import styles from "./route-motion.module.css";

export function RouteMotion({ children }: { children: ReactNode }) {
  const pathname = usePathname();
  const previousPath = useRef<string | null>(null);
  const region = useRef<HTMLDivElement>(null);
  const glass = useRef<HTMLDivElement>(null);

  useGSAP(() => {
    const previous = previousPath.current;
    previousPath.current = pathname;

    if (!previous || previous === pathname || prefersReducedMotion() || isOpeningFilm()) return;

    gsap.timeline({ defaults: { ease: motionEase } })
      .fromTo(region.current, { opacity: 0.9 }, { opacity: 1, duration: 0.6, clearProps: "opacity" }, 0)
      .fromTo(glass.current, { autoAlpha: 0 }, { autoAlpha: 0.32, duration: 0.3 }, 0)
      .to(glass.current, { autoAlpha: 0, duration: 0.38, clearProps: "opacity,visibility" }, 0.3);
  }, { dependencies: [pathname], revertOnUpdate: true });

  return (
    <>
      <div ref={region}>{children}</div>
      <div className={styles.glass} ref={glass} aria-hidden="true" />
    </>
  );
}
