import { useId, useState } from "react";
import { useLocale } from "@/shared/i18n";
import type { PromotionImage } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";

const ALLOWED_TYPES = new Set(["image/jpeg", "image/png", "image/webp"]);
const MAX_IMAGE_BYTES = 2 * 1024 * 1024;
const MAX_IMAGES = 4;

export interface PromotionImagePickerProps {
  retainedImages?: readonly PromotionImage[];
  onRemoveRetained?: (imageId: string) => void;
  newFiles: readonly File[];
  onChangeNewFiles: (files: File[]) => void;
  disabled?: boolean;
}

export function PromotionImagePicker({
  retainedImages = [],
  onRemoveRetained,
  newFiles,
  onChangeNewFiles,
  disabled = false,
}: PromotionImagePickerProps) {
  const { locale } = useLocale();
  const m = publishingMessages[locale].promotions;
  const inputId = useId();
  const [error, setError] = useState<string | null>(null);

  const handleSelect = (event: React.ChangeEvent<HTMLInputElement>) => {
    const picked = Array.from(event.target.files ?? []);
    event.target.value = "";
    if (picked.length === 0) return;

    if (retainedImages.length + newFiles.length + picked.length > MAX_IMAGES) {
      setError(m.imageLimitError);
      return;
    }

    for (const file of picked) {
      if (!ALLOWED_TYPES.has(file.type)) {
        setError(m.imageTypeError);
        return;
      }
      if (file.size > MAX_IMAGE_BYTES) {
        setError(m.imageSizeError);
        return;
      }
    }

    setError(null);
    onChangeNewFiles([...newFiles, ...picked]);
  };

  const total = retainedImages.length + newFiles.length;

  return (
    <div className="flex flex-col gap-2">
      <label
        htmlFor={inputId}
        className="text-sm font-medium text-[var(--text)]"
      >
        {m.attachImages}
      </label>
      <input
        id={inputId}
        type="file"
        accept="image/jpeg,image/png,image/webp"
        multiple
        disabled={disabled || total >= MAX_IMAGES}
        onChange={handleSelect}
        className="block w-full text-sm text-[var(--muted)] file:mr-3 file:min-h-[44px] file:rounded-[var(--radius-control)] file:border file:border-[var(--line)] file:bg-[var(--soft)] file:px-3 file:text-sm file:font-semibold file:text-[var(--text)]"
      />

      {error && (
        <p
          role="alert"
          className="text-sm font-medium text-rose-600 dark:text-rose-400"
        >
          {error}
        </p>
      )}

      {total > 0 && (
        <ul className="flex flex-wrap gap-2">
          {retainedImages.map((img, index) => (
            <li
              key={img.imageId}
              className="flex items-center gap-2 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)] px-2.5 py-1.5 text-xs"
            >
              <img
                src={img.url}
                alt={`#${index + 1}`}
                className="h-8 w-8 rounded object-cover"
              />
              {onRemoveRetained && (
                <button
                  type="button"
                  disabled={disabled}
                  aria-label={m.removeImage.replace("{name}", `#${index + 1}`)}
                  onClick={() => onRemoveRetained(img.imageId)}
                  className="min-h-[32px] px-1.5 font-semibold text-rose-600 hover:underline dark:text-rose-400"
                >
                  ×
                </button>
              )}
            </li>
          ))}
          {newFiles.map((file, index) => (
            <li
              key={`${file.name}-${index}`}
              className="flex items-center gap-2 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)] px-2.5 py-1.5 text-xs text-[var(--text)]"
            >
              <span className="max-w-[12rem] truncate">{file.name}</span>
              <button
                type="button"
                disabled={disabled}
                aria-label={m.removeImage.replace("{name}", file.name)}
                onClick={() =>
                  onChangeNewFiles(newFiles.filter((_, i) => i !== index))
                }
                className="min-h-[32px] px-1.5 font-semibold text-rose-600 hover:underline dark:text-rose-400"
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
