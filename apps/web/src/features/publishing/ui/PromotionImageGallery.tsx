import { useLocale } from "@/shared/i18n";
import type { PromotionImage } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";

export interface PromotionImageGalleryProps {
  images: readonly PromotionImage[];
  authorName: string;
  onSelectImage?: (index: number, trigger: HTMLButtonElement) => void;
}

const layoutClasses: Record<number, string> = {
  1: "grid-cols-1",
  2: "grid-cols-2",
  3: "grid-cols-2",
  4: "grid-cols-2",
};

function itemLayoutClass(count: number, index: number): string {
  if (count === 1) return "aspect-video w-full";
  if (count === 3 && index === 0) return "row-span-2 aspect-[4/5] h-full";
  return "aspect-square w-full";
}

/**
 * Adaptive 1-4 image gallery for promotional posts, reusable across the
 * shared feed, business workspace, and admin moderation views.
 */
export function PromotionImageGallery({
  images,
  authorName,
  onSelectImage,
}: PromotionImageGalleryProps) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const visible = images.slice(0, 4);

  if (visible.length === 0) return null;

  const total = visible.length;
  const gridClass = layoutClasses[total] ?? "grid-cols-2";

  return (
    <div
      className={`grid min-w-0 w-full gap-1.5 overflow-hidden rounded-[var(--radius-control)] ${gridClass}`}
    >
      {visible.map((image, index) => {
        const label = copy.galleryImageLabel
          .replace("{index}", String(index + 1))
          .replace("{total}", String(total))
          .replace("{name}", () => authorName);

        return (
          <button
            key={image.imageId}
            type="button"
            aria-label={label}
            onClick={(event) => onSelectImage?.(index, event.currentTarget)}
            className={`group relative min-h-11 min-w-11 cursor-pointer overflow-hidden border border-[var(--line)]/40 bg-[var(--soft)] p-0 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--action)] ${itemLayoutClass(total, index)}`}
          >
            <img
              src={image.url}
              alt={label}
              loading="lazy"
              referrerPolicy="no-referrer"
              className="h-full w-full object-cover transition-transform duration-200 group-hover:scale-[1.02] motion-reduce:transition-none motion-reduce:group-hover:scale-100"
            />
          </button>
        );
      })}
    </div>
  );
}
