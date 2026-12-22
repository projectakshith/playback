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
        { opacity: 0.65, y: 10, filter: "blur(6px)" },
        { opacity: 1, y: 0, filter: "blur(0px)", duration: 0.72, clearProps: "opacity,transform,filter" },
        0,
      )
      .fromTo(glass.current, { autoAlpha: 0 }, { autoAlpha: 0.24, duration: 0.26 }, 0)
      .to(glass.current, { autoAlpha: 0, duration: 0.4, clearProps: "opacity,visibility" }, 0.26);
  }, { dependencies: [pathname], revertOnUpdate: true });

  return (
    <>
      <div ref={region}>{children}</div>
      <div className={styles.glass} ref={glass} aria-hidden="true" />
    </>
  );
}
