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

    gsap.timeline({ defaults: { ease: "power3.out" } })
      .fromTo(
        region.current,
        { opacity: 0.72, y: 12 },
        { opacity: 1, y: 0, duration: 0.62, clearProps: "opacity,transform" },
        0,
      )
      .fromTo(glass.current, { autoAlpha: 0 }, { autoAlpha: 0.24, duration: 0.26, ease: motionEase }, 0)
      .to(glass.current, { autoAlpha: 0, duration: 0.36, ease: motionEase, clearProps: "opacity,visibility" }, 0.26);
  }, { dependencies: [pathname], revertOnUpdate: true });

  return (
    <>
      <div ref={region}>{children}</div>
      <div className={styles.glass} ref={glass} aria-hidden="true" />
    </>
  );
}
