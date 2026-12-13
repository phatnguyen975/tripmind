import { useEffect, useId, useMemo, useState } from "react";
import { Upload, X } from "lucide-react";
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

  const previewUrls = useMemo(
    () => newFiles.map((file) => URL.createObjectURL(file)),
    [newFiles],
  );

  useEffect(() => {
    return () => {
      for (const url of previewUrls) {
        URL.revokeObjectURL(url);
      }
    };
  }, [previewUrls]);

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
  const isFull = disabled || total >= MAX_IMAGES;

  return (
    <div className="flex flex-col gap-3">
      <div className="rounded-md border-2 border-dashed border-[var(--line)] bg-[var(--soft)]/30 p-4 transition-colors">
        <label
          htmlFor={inputId}
          className={`flex flex-col items-center justify-center gap-2 text-center ${
            isFull
              ? "cursor-not-allowed opacity-60"
              : "cursor-pointer hover:text-[var(--route)]"
          }`}
        >
          <span className="flex h-10 w-10 items-center justify-center rounded-full bg-[var(--soft)] text-[var(--route)]">
            <Upload size={20} aria-hidden="true" />
          </span>
          <span className="text-sm font-medium text-[var(--text)]">
            {m.attachImages}
          </span>
        </label>
        <input
          id={inputId}
          type="file"
          accept="image/jpeg,image/png,image/webp"
          multiple
          disabled={isFull}
          onChange={handleSelect}
          className="sr-only"
        />

        {total > 0 && (
          <ul className="mt-4 flex flex-wrap gap-3">
            {retainedImages.map((img, index) => (
              <li
                key={img.imageId}
                className="relative h-24 w-24 overflow-hidden rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)]"
              >
                <img
                  src={img.url}
                  alt={`#${index + 1}`}
                  className="h-full w-full object-cover"
                />
                {onRemoveRetained && (
                  <button
                    type="button"
                    disabled={disabled}
                    aria-label={m.removeImage.replace(
                      "{name}",
                      `#${index + 1}`,
                    )}
                    onClick={() => onRemoveRetained(img.imageId)}
                    className="absolute top-1 right-1 flex h-6 w-6 cursor-pointer items-center justify-center rounded-full bg-transparent text-white drop-shadow transition-colors hover:bg-sky-100 hover:text-sky-700"
                  >
                    <X size={14} aria-hidden="true" />
                  </button>
                )}
              </li>
            ))}
            {newFiles.map((file, index) => (
              <li
                key={`${file.name}-${index}`}
                className="relative h-24 w-24 overflow-hidden rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)]"
              >
                <img
                  src={previewUrls[index]}
                  alt={file.name}
                  className="h-full w-full object-cover"
                />
                <button
                  type="button"
                  disabled={disabled}
                  aria-label={m.removeImage.replace("{name}", file.name)}
                  onClick={() =>
                    onChangeNewFiles(newFiles.filter((_, i) => i !== index))
                  }
                  className="absolute top-1 right-1 flex h-6 w-6 cursor-pointer items-center justify-center rounded-full bg-transparent text-white drop-shadow transition-colors hover:bg-sky-100 hover:text-sky-700"
                >
                  <X size={14} aria-hidden="true" />
                </button>
              </li>
            ))}
          </ul>
        )}
      </div>

      {error && (
        <p
          role="alert"
          className="text-sm font-medium text-rose-600 dark:text-rose-400"
        >
          {error}
        </p>
      )}
    </div>
  );
}
