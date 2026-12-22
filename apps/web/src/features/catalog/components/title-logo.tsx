import Image from "next/image";
import { ViewTransition } from "react";
import { filmOpenTransition } from "@/components/motion/tokens";
import type { MediaTitle } from "../types";
import styles from "./title-logo.module.css";

export function TitleLogo({ title, className = "" }: { title: MediaTitle; className?: string }) {
  return (
    <ViewTransition
      name={`film-logo-${title.id}`}
      share={{ [filmOpenTransition]: "film-logo", default: "none" }}
      default="none"
    >
      <h1 className={`${styles.title} ${className}`}>
        {title.logo ? (
          <Image
            src={title.logo.src}
            alt={title.title}
            width={title.logo.width}
            height={title.logo.height}
            unoptimized
            priority
            className={styles.logo}
          />
        ) : title.title}
      </h1>
    </ViewTransition>
  );
}
