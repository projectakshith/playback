import Link from "next/link";
import styles from "./brand.module.css";

export function Brand() {
  return (
    <Link href="/" className={styles.brand} aria-label="Playback home">
      <span className={styles.mark} aria-hidden="true"><span /></span>
      <span>playback<span className={styles.period}>.</span></span>
    </Link>
  );
}
