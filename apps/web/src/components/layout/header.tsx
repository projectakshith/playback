"use client";

import { useEffect, useRef } from "react";
import { Bookmark, Clapperboard, Flame, Search, Trophy, Tv } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Brand } from "@/components/ui/brand";
import { gsap, motionEase, prefersReducedMotion } from "@/components/motion/gsap";
import styles from "./header.module.css";

const navigation = [
  { href: "/movies", label: "Movies", icon: Clapperboard },
  { href: "/shows", label: "TV Shows", icon: Tv },
  { href: "/anime", label: "Anime", icon: Flame },
  { href: "/sports", label: "Sports", icon: Trophy },
];

export function Header() {
  const pathname = usePathname();
  const navRef = useRef<HTMLElement>(null);
  const indicatorRef = useRef<HTMLSpanElement>(null);
  const isFirst = useRef(true);

  const isOverlay =
    pathname === "/" ||
    pathname === "/movies" ||
    pathname === "/shows" ||
    pathname === "/anime" ||
    pathname.startsWith("/title/") ||
    pathname.startsWith("/watch/");

  // Slide the hairline underline smoothly to the active desktop nav link.
  useEffect(() => {
    const nav = navRef.current;
    const indicator = indicatorRef.current;
    if (!nav || !indicator) return;

    const update = (immediate: boolean) => {
      const active = nav.querySelector<HTMLAnchorElement>("a[aria-current='page']");
      if (!active || window.innerWidth <= 800) {
        gsap.to(indicator, { opacity: 0, duration: immediate ? 0 : 0.2 });
        return;
      }

      const navRect = nav.getBoundingClientRect();
      const linkRect = active.getBoundingClientRect();
      const x = linkRect.left - navRect.left;
      const width = linkRect.width;

      if (immediate || prefersReducedMotion()) {
        gsap.set(indicator, { x, width, opacity: 1 });
      } else {
        gsap.to(indicator, { x, width, opacity: 1, duration: 0.55, ease: motionEase });
      }
    };

    update(isFirst.current);
    isFirst.current = false;

    const onResize = () => update(true);
    window.addEventListener("resize", onResize);
    return () => window.removeEventListener("resize", onResize);
  }, [pathname]);

  return (
    <header className={`${styles.header} ${isOverlay ? styles.overlay : ""}`}>
      <div className={styles.inner}>
        <Brand />
        <nav ref={navRef} className={styles.navigation} aria-label="Main navigation">
          {navigation.map(({ href, label, icon: Icon }) => (
            <Link
              key={href}
              href={href}
              className={styles.navLink}
              aria-current={pathname === href ? "page" : undefined}
            >
              <Icon size={18} strokeWidth={1.7} aria-hidden />
              <span>{label}</span>
            </Link>
          ))}
          <Link
            href="/watchlist"
            className={`${styles.navLink} ${styles.mobileOnly}`}
            aria-current={pathname === "/watchlist" ? "page" : undefined}
          >
            <Bookmark size={18} strokeWidth={1.7} aria-hidden />
            <span>My list</span>
          </Link>
          <span ref={indicatorRef} className={styles.underline} aria-hidden="true" />
        </nav>

        <div className={styles.actions}>
          <Link
            className={styles.iconAction}
            href="/watchlist"
            aria-label="My list"
            title="My list"
            aria-current={pathname === "/watchlist" ? "page" : undefined}
          >
            <Bookmark size={18} strokeWidth={1.75} aria-hidden />
          </Link>
          <Link
            className={styles.iconAction}
            href="/search"
            aria-label="Search movies, shows, and anime"
            title="Search"
            aria-current={pathname === "/search" ? "page" : undefined}
          >
            <Search size={18} strokeWidth={1.8} aria-hidden />
          </Link>
        </div>
      </div>
    </header>
  );
}
