import { useEffect, useRef, useState, type FormEvent } from "react";
import { X } from "lucide-react";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, Spinner } from "@/shared/ui";
import type { MatchingCandidate } from "../api/matchingSchemas";
import { formatMatchingMessage, matchingMessages } from "../locales/messages";
import {
  createIdempotencyKey,
  REPORT_REASON_MAX_LENGTH,
  validateReportReason,
} from "../model/reportDraft";

export interface ReportMemberDialogProps {
  candidate: MatchingCandidate | null;
  isSubmitting: boolean;
  submitError: { kind: "network" | "keyReused" | "notFound" | "error" } | null;
  onSubmit: (payload: {
    candidate: MatchingCandidate;
    reason: string;
    idempotencyKey: string;
  }) => void;
  onClose: () => void;
}

export function ReportMemberDialog({
  candidate,
  isSubmitting,
  submitError,
  onSubmit,
  onClose,
}: ReportMemberDialogProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale].reportDialog;
  const dialogRef = useRef<HTMLDialogElement>(null);
  const [reason, setReason] = useState("");
  const [validationError, setValidationError] = useState<string | null>(null);
  const idempotencyKeyRef = useRef<string>(createIdempotencyKey());

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;
    if (candidate) {
      if (!dialog.open) {
        if (typeof dialog.showModal === "function") {
          dialog.showModal();
        } else {
          dialog.setAttribute("open", "");
        }
      }
    } else if (dialog.open) {
      if (typeof dialog.close === "function") {
        dialog.close();
      } else {
        dialog.removeAttribute("open");
      }
    }
  }, [candidate]);

  if (!candidate) return null;

  const trimmedLength = reason.trim().length;

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const result = validateReportReason(reason);
    if (!result.ok) {
      setValidationError(
        result.error === "required"
          ? msg.validationRequired
          : msg.validationTooLong,
      );
      return;
    }
    setValidationError(null);
    onSubmit({
      candidate,
      reason: result.trimmed,
      idempotencyKey: idempotencyKeyRef.current,
    });
  };

  const errorBannerText =
    submitError?.kind === "network"
      ? msg.networkError
      : submitError?.kind === "keyReused"
        ? msg.keyReused
        : submitError?.kind === "notFound"
          ? msg.notFound
          : submitError
            ? msg.genericError
            : null;

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby="report-member-title"
      onCancel={(event) => {
        event.preventDefault();
        if (!isSubmitting) onClose();
      }}
      className="m-auto w-[min(100%-2rem,32rem)] rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)] backdrop:bg-black/40"
    >
      <form onSubmit={handleSubmit} noValidate className="space-y-4">
        <div className="flex items-start justify-between gap-3">
          <h2
            id="report-member-title"
            className="text-xl font-bold text-[var(--text)]"
          >
            {formatMatchingMessage(msg.title, { name: candidate.displayName })}
          </h2>
          <button
            type="button"
            aria-label={msg.close}
            disabled={isSubmitting}
            onClick={onClose}
            className="grid h-11 w-11 shrink-0 cursor-pointer place-items-center rounded-[var(--radius-control)] border border-[var(--line)] text-[var(--text)] hover:bg-[var(--soft)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
          >
            <X aria-hidden="true" size={18} />
          </button>
        </div>

        <p className="text-sm text-[var(--muted)]">{msg.description}</p>

        <div className="space-y-1.5">
          <div className="flex items-center justify-between gap-2">
            <label
              htmlFor="report-reason-input"
              className="text-sm font-semibold text-[var(--text)]"
            >
              {msg.reasonLabel}
            </label>
            <span className="text-xs font-medium text-[var(--muted)]">
              {formatMatchingMessage(msg.counter, {
                count: trimmedLength,
                max: REPORT_REASON_MAX_LENGTH,
              })}
            </span>
          </div>

          <textarea
            id="report-reason-input"
            rows={4}
            value={reason}
            onChange={(event) => {
              setReason(event.target.value);
              if (validationError) setValidationError(null);
            }}
            placeholder={msg.reasonPlaceholder}
            aria-invalid={validationError ? "true" : undefined}
            aria-describedby={
              validationError ? "report-reason-error" : undefined
            }
            className="w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-3 text-sm text-[var(--text)] placeholder:text-[var(--muted)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
          />

          {validationError ? (
            <p
              id="report-reason-error"
              role="alert"
              className="text-sm font-medium text-[var(--error)]"
            >
              {validationError}
            </p>
          ) : null}
        </div>

        {errorBannerText ? (
          <FeedbackBanner tone="error" message={errorBannerText} />
        ) : null}

        <div className="flex flex-wrap items-center justify-end gap-2 pt-2">
          <Button
            type="button"
            variant="secondary"
            disabled={isSubmitting}
            onClick={onClose}
          >
            {msg.cancel}
          </Button>
          <Button type="submit" variant="primary" disabled={isSubmitting}>
            {isSubmitting ? (
              <Spinner label={msg.submitting} />
            ) : submitError?.kind === "network" ? (
              msg.retry
            ) : (
              msg.submit
            )}
          </Button>
        </div>
      </form>
    </dialog>
  );
}
