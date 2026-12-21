"use client";

import { Bookmark, Clapperboard, Compass, Search, Tv } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { Brand } from "@/components/ui/brand";
import styles from "./header.module.css";

const navigation = [
  { href: "/", label: "Discover", icon: Compass },
  { href: "/movies", label: "Movies", icon: Clapperboard },
  { href: "/shows", label: "TV Shows", icon: Tv },
  { href: "/watchlist", label: "My list", icon: Bookmark },
];

export function Header() {
  const pathname = usePathname();

  return (
    <header className={`${styles.header} ${(pathname === "/" || pathname.startsWith("/title/") || pathname.startsWith("/watch/")) ? styles.overlay : ""}`}>
      <div className={styles.inner}>
        <Brand />
        <nav className={styles.navigation} aria-label="Main navigation">
          {navigation.map(({ href, label, icon: Icon }) => (
            <Link
              key={href}
              href={href}
              className={styles.navLink}
              aria-current={pathname === href ? "page" : undefined}
            >
              <Icon size={19} strokeWidth={1.75} aria-hidden />
              <span>{label}</span>
            </Link>
          ))}
        </nav>
        <Link
          className={styles.search}
          href="/search"
          aria-label="Search movies and TV shows"
          aria-current={pathname === "/search" ? "page" : undefined}
        >
          <Search size={19} strokeWidth={1.8} aria-hidden />
          <span>Search</span>
        </Link>
      </div>
    </header>
  );
}
