"use client";

import { useState } from "react";
import Image from "next/image";
import type { MediaTitle } from "@/features/catalog/types";
import { MediaCard } from "@/features/catalog/components/media-card";
import styles from "./tabbed-shelf.module.css";

export interface TabbedShelfTab {
  id: string;
  label: string;
  logo?: string;
  titles: MediaTitle[];
}

interface TabbedShelfProps {
  id: string;
  heading: string;
  tabs: TabbedShelfTab[];
  variant?: "landscape" | "poster";
}

export function TabbedShelf({ id, heading, tabs, variant = "poster" }: TabbedShelfProps) {
  const [activeId, setActiveId] = useState(tabs[0]?.id ?? "");
  if (!tabs.length) return null;

  const activeTab = tabs.find((tab) => tab.id === activeId) ?? tabs[0];

  return (
    <section id={id} className={styles.section} aria-label={heading}>
      <div className={styles.header}>
        <div className={styles.titleRow}>
          <h2>{heading}</h2>
          <span className={styles.rule} aria-hidden="true" />
        </div>
        <div className={styles.tabs} role="tablist" aria-label={heading} data-lenis-prevent-horizontal>
          {tabs.map((tab) => {
            const active = tab.id === activeTab.id;
            return (
              <button
                key={tab.id}
                type="button"
                role="tab"
                aria-selected={active}
                className={styles.tab}
                onClick={() => setActiveId(tab.id)}
              >
                {tab.logo && (
                  <Image src={tab.logo} alt="" width={22} height={22} unoptimized />
                )}
                <span>{tab.label}</span>
              </button>
            );
          })}
        </div>
      </div>

      <div
        key={activeTab.id}
        className={`${styles.track} ${variant === "landscape" ? styles.landscape : styles.poster}`}
        data-lenis-prevent-horizontal
      >
        {activeTab.titles.map((title) => (
          <MediaCard key={title.id} title={title} variant={variant} />
        ))}
      </div>
    </section>
  );
}
