import { useEffect, useRef } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, Spinner } from "@/shared/ui";
import type { MatchingCandidate } from "../api/matchingSchemas";
import { formatMatchingMessage, matchingMessages } from "../locales/messages";

export interface BlockMemberDialogProps {
  candidate: MatchingCandidate | null;
  isSubmitting: boolean;
  errorMessage: string | null;
  onConfirm: (candidate: MatchingCandidate) => void;
  onCancel: () => void;
}

export function BlockMemberDialog({
  candidate,
  isSubmitting,
  errorMessage,
  onConfirm,
  onCancel,
}: BlockMemberDialogProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale].blockDialog;
  const dialogRef = useRef<HTMLDialogElement>(null);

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

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby="block-member-title"
      onCancel={(event) => {
        event.preventDefault();
        if (!isSubmitting) onCancel();
      }}
      className="m-auto w-[min(100%-2rem,30rem)] rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)] backdrop:bg-black/40"
    >
      <div className="space-y-4">
        <h2
          id="block-member-title"
          className="text-xl font-bold text-[var(--text)]"
        >
          {formatMatchingMessage(msg.title, { name: candidate.displayName })}
        </h2>
        <p className="text-sm text-[var(--muted)]">{msg.description}</p>

        {errorMessage ? (
          <FeedbackBanner tone="error" message={errorMessage} />
        ) : null}

        <div className="flex flex-wrap items-center justify-end gap-2 pt-2">
          <Button
            type="button"
            variant="secondary"
            disabled={isSubmitting}
            onClick={onCancel}
          >
            {msg.cancel}
          </Button>
          <Button
            type="button"
            variant="primary"
            disabled={isSubmitting}
            onClick={() => onConfirm(candidate)}
          >
            {isSubmitting ? <Spinner label={msg.confirming} /> : msg.confirm}
          </Button>
        </div>
      </div>
    </dialog>
  );
}
