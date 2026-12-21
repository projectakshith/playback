import type { MediaTitle } from "@/features/catalog/types";
import styles from "./featured-picker.module.css";

interface FeaturedPickerProps {
  titles: MediaTitle[];
  activeIndex: number;
  onSelect: (index: number) => void;
}

export function FeaturedPicker({ titles, activeIndex, onSelect }: FeaturedPickerProps) {
  return (
    <div className={styles.picker} role="group" aria-label="Select featured title">
      {titles.map((title, index) => (
        <button
          key={title.id}
          type="button"
          className={styles.indicator}
          aria-pressed={index === activeIndex}
          aria-label={`Show ${title.title}`}
          title={title.title}
          onClick={() => onSelect(index)}
        />
      ))}
    </div>
  );
}
