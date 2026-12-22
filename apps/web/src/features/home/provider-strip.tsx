import Image from "next/image";
import type { ProviderSummary } from "@/features/catalog/types";
import styles from "./provider-strip.module.css";

interface ProviderStripProps {
  providers: ProviderSummary[];
  availableShelfIds: Set<string>;
}

export function ProviderStrip({ providers, availableShelfIds }: ProviderStripProps) {
  const visible = providers.filter((p) => p.logo);
  if (!visible.length) return null;

  return (
    <section className={styles.strip} aria-label="Streaming in India">
      <span className={styles.label}>Streaming in India</span>
      <div className={styles.row} data-lenis-prevent-horizontal>
        {visible.map((provider) => {
          const hasShelf = availableShelfIds.has(provider.id);
          const inner = (
            <>
              {provider.logo && (
                <Image src={provider.logo} alt="" width={28} height={28} unoptimized />
              )}
              <span>{provider.name}</span>
            </>
          );

          return hasShelf ? (
            <a key={provider.name} href={`#${provider.id}`} className={styles.chip}>
              {inner}
            </a>
          ) : (
            <span key={provider.name} className={`${styles.chip} ${styles.static}`}>
              {inner}
            </span>
          );
        })}
      </div>
    </section>
  );
}
