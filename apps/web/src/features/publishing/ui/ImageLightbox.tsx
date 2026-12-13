import { ChevronLeft, ChevronRight, X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import type { PromotionImage } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";

export interface ImageLightboxProps {
  images: readonly PromotionImage[];
  authorName: string;
  initialIndex: number | null;
  onClose: () => void;
}

/**
 * Accessible modal image lightbox supporting Previous/Next buttons,
 * ArrowLeft/ArrowRight/Escape keys, and reduced motion.
 */
export function ImageLightbox({
  images,
  authorName,
  initialIndex,
  onClose,
}: ImageLightboxProps) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const titleId = useId();
  const dialogRef = useRef<HTMLDialogElement>(null);
  const closeButtonRef = useRef<HTMLButtonElement>(null);
  const [index, setIndex] = useState(initialIndex ?? 0);

  useEffect(() => {
    if (initialIndex === null) return;
    const dialog = dialogRef.current;
    if (dialog && !dialog.open) {
      if (typeof dialog.showModal === "function") {
        dialog.showModal();
      } else {
        dialog.setAttribute("open", "");
      }
    }
    closeButtonRef.current?.focus();
  }, [initialIndex]);

  if (initialIndex === null || images.length === 0) return null;

  const total = images.length;
  const safeIndex = ((index % total) + total) % total;
  const current = images[safeIndex];
  const title = copy.lightboxTitle.replace("{name}", () => authorName);
  const imageLabel = copy.galleryImageLabel
    .replace("{index}", String(safeIndex + 1))
    .replace("{total}", String(total))
    .replace("{name}", () => authorName);

  const step = (delta: number) => {
    setIndex((prev) => (prev + delta + total) % total);
  };

  const handleClose = () => {
    const dialog = dialogRef.current;
    if (dialog?.open && typeof dialog.close === "function") {
      dialog.close();
    }
    onClose();
  };

  return (
    <dialog
      ref={dialogRef}
      id="lightbox-dialog"
      aria-modal="true"
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault();
        handleClose();
      }}
      onKeyDown={(event) => {
        if (event.key === "Escape") {
          event.preventDefault();
          handleClose();
        } else if (event.key === "ArrowLeft" && total > 1) {
          event.preventDefault();
          step(-1);
        } else if (event.key === "ArrowRight" && total > 1) {
          event.preventDefault();
          step(1);
        }
      }}
      onClick={(event) => {
        if (event.target === dialogRef.current) handleClose();
      }}
      className="m-auto w-[min(92vw,48rem)] rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-4 text-[var(--text)] shadow-xl backdrop:bg-black/75"
    >
      <div className="flex items-center justify-between gap-3 pb-3">
        <h2 id={titleId} className="text-base font-bold">
          {title}
        </h2>
        <div className="flex items-center gap-2">
          <span className="text-sm font-semibold text-[var(--muted)]">
            {`${safeIndex + 1} / ${total}`}
          </span>
          <button
            ref={closeButtonRef}
            type="button"
            aria-label={copy.close}
            onClick={handleClose}
            className="inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]"
          >
            <X size={20} aria-hidden="true" />
          </button>
        </div>
      </div>

      <div className="relative flex items-center justify-center overflow-hidden rounded-[var(--radius-control)] bg-[var(--soft)]">
        <img
          src={current.url}
          alt={imageLabel}
          referrerPolicy="no-referrer"
          className="max-h-[70vh] w-full object-contain"
        />
      </div>

      {total > 1 && (
        <div className="flex items-center justify-between pt-3">
          <button
            type="button"
            aria-label={copy.lightboxPrevious}
            onClick={() => step(-1)}
            className="inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center gap-1 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 font-semibold text-[var(--text)] hover:bg-[var(--soft)]"
          >
            <ChevronLeft size={20} aria-hidden="true" />
            <span>{copy.lightboxPrevious}</span>
          </button>
          <button
            type="button"
            aria-label={copy.lightboxNext}
            onClick={() => step(1)}
            className="inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center gap-1 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 font-semibold text-[var(--text)] hover:bg-[var(--soft)]"
          >
            <span>{copy.lightboxNext}</span>
            <ChevronRight size={20} aria-hidden="true" />
          </button>
        </div>
      )}
    </dialog>
  );
}
