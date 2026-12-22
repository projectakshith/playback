"use client";

import type { ReactNode } from "react";
import { useRef } from "react";
import { usePathname } from "next/navigation";
import { ScrollTrigger, gsap, isOpeningFilm, motionEase, prefersReducedMotion, useGSAP } from "./gsap";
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

    ScrollTrigger.refresh();

    gsap.timeline({ defaults: { ease: motionEase } })
      .fromTo(
        region.current,
        { opacity: 0.7, y: 10 },
        { opacity: 1, y: 0, duration: 0.62, clearProps: "opacity,transform" },
        0,
      )
      .fromTo(glass.current, { autoAlpha: 0 }, { autoAlpha: 0.22, duration: 0.24 }, 0)
      .to(glass.current, { autoAlpha: 0, duration: 0.36, clearProps: "opacity,visibility" }, 0.24);
  }, { dependencies: [pathname], revertOnUpdate: true });

  return (
    <>
      <div ref={region}>{children}</div>
      <div className={styles.glass} ref={glass} aria-hidden="true" />
    </>
  );
}
