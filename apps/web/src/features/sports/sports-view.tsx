"use client";

import { useRef } from "react";
import { Flag, Radio, Trophy } from "lucide-react";
import { gsap, motionEase, prefersReducedMotion, useGSAP } from "@/components/motion/gsap";
import styles from "./sports-view.module.css";

const categories = [
  { id: "football", name: "Football", detail: "Premier League · Champions League · La Liga", status: "No live source" },
  { id: "f1", name: "Formula 1", detail: "Practice · Qualifying · Grand Prix", status: "No live source" },
  { id: "cricket", name: "Cricket", detail: "ICC · Test · T20 · ODI", status: "No live source" },
  { id: "basketball", name: "Basketball", detail: "NBA · EuroLeague · Playoffs", status: "No live source" },
  { id: "tennis", name: "Tennis", detail: "Grand Slams · ATP · WTA", status: "No live source" },
  { id: "combat", name: "Combat", detail: "MMA · Boxing · Main Cards", status: "No live source" },
];

export function SportsView() {
  const pageRef = useRef<HTMLElement>(null);

  useGSAP(() => {
    if (!pageRef.current || prefersReducedMotion()) return;
    const header = pageRef.current.querySelector("[data-sports-head]");
    const cards = pageRef.current.querySelectorAll("[data-sports-card]");
    const tl = gsap.timeline({ defaults: { ease: motionEase } });
    if (header) {
      tl.fromTo(header, { opacity: 0, y: 14 }, { opacity: 1, y: 0, duration: 0.7, clearProps: "opacity,transform" }, 0);
    }
    if (cards.length) {
      tl.fromTo(cards, { opacity: 0, y: 18 }, { opacity: 1, y: 0, duration: 0.74, stagger: 0.05, clearProps: "opacity,transform" }, 0.08);
    }
  }, { scope: pageRef });

  return (
    <main className={`page-shell ${styles.page}`} ref={pageRef}>
      <div className={styles.header} data-sports-head>
        <h1>Sports</h1>
        <p>Live matches and race weekends will appear here once a sports feed is connected.</p>
      </div>

      <div className={styles.grid}>
        {categories.map((item) => (
          <article key={item.id} className={styles.card} data-sports-card>
            <div className={styles.top}>
              <span className={styles.icon}>
                {item.id === "f1" ? <Flag size={18} strokeWidth={1.7} aria-hidden /> : <Trophy size={18} strokeWidth={1.7} aria-hidden />}
              </span>
              <span className={styles.badge}>
                <Radio size={12} aria-hidden />
                {item.status}
              </span>
            </div>
            <h2>{item.name}</h2>
            <p>{item.detail}</p>
          </article>
        ))}
      </div>
    </main>
  );
}
