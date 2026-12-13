import { lazy, Suspense, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { createPromotion } from "../api/publishingApi";
import type { RichTextDocument } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { momentTextLength } from "../model/momentTextLength";
import { PromotionImagePicker } from "./PromotionImagePicker";

const MomentEditor = lazy(() => import("../editor/MomentEditor"));

const EMPTY_DOC: RichTextDocument = {
  type: "doc",
  content: [{ type: "paragraph" }],
};

export interface PromotionCreateComposerProps {
  client: HttpClient;
  onCreated: () => void;
  onCancel: () => void;
}

export function PromotionCreateComposer({
  client,
  onCreated,
  onCancel,
}: PromotionCreateComposerProps) {
  const { locale } = useLocale();
  const m = publishingMessages[locale].promotions;
  const [content, setContent] = useState<RichTextDocument>(EMPTY_DOC);
  const [files, setFiles] = useState<File[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [canRetrySameKey, setCanRetrySameKey] = useState(false);
  const idempotencyKeyRef = useRef<string | null>(null);

  const length = momentTextLength(content);
  const isLengthValid = length >= 1 && length <= 5000;

  const invalidateKey = () => {
    idempotencyKeyRef.current = null;
    setCanRetrySameKey(false);
  };

  const submit = async (reuseKey: boolean) => {
    if (!isLengthValid) {
      setError(m.textLengthError);
      return;
    }

    const key =
      reuseKey && idempotencyKeyRef.current
        ? idempotencyKeyRef.current
        : crypto.randomUUID();
    idempotencyKeyRef.current = key;

    setSubmitting(true);
    setError(null);
    try {
      await createPromotion(client, { content, images: files, key });
      onCreated();
    } catch (err) {
      setError(err instanceof Error ? err.message : m.tryAgain);
      setCanRetrySameKey(true);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <section className="flex flex-col gap-4 rounded-md border border-[var(--line)] bg-[var(--surface)] p-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-lg font-semibold text-[var(--text)]">
          {m.composerTitle}
        </h2>
        <span className="text-xs text-[var(--muted)]">{length} / 5,000</span>
      </div>

      <Suspense
        fallback={
          <div className="min-h-[8rem] rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)] p-3 text-sm text-[var(--muted)]">
            …
          </div>
        }
      >
        <MomentEditor
          locale={locale}
          initialContent={content}
          readOnly={submitting}
          showCounter={false}
          onChange={(doc) => {
            setContent(doc);
            invalidateKey();
          }}
        />
      </Suspense>

      <PromotionImagePicker
        newFiles={files}
        onChangeNewFiles={(next) => {
          setFiles(next);
          invalidateKey();
        }}
        disabled={submitting}
      />

      {error && (
        <div
          role="alert"
          className="flex flex-wrap items-center justify-between gap-2 rounded-[var(--radius-control)] border border-rose-500/40 bg-rose-50 p-3 text-sm text-rose-900 dark:bg-rose-950/50 dark:text-rose-100"
        >
          <span>{error}</span>
          {canRetrySameKey && (
            <Button
              type="button"
              variant="secondary"
              disabled={submitting}
              onClick={() => void submit(true)}
            >
              {m.tryAgain}
            </Button>
          )}
        </div>
      )}

      <div className="flex flex-wrap justify-end gap-2">
        <Button
          type="button"
          variant="secondary"
          disabled={submitting}
          onClick={onCancel}
        >
          {m.cancelComposer}
        </Button>
        <Button
          type="button"
          disabled={submitting}
          onClick={() => void submit(false)}
        >
          {submitting ? m.submitting : m.submitForReview}
        </Button>
      </div>
    </section>
  );
}
