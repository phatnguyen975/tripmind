import { useEffect } from "react";
import { Button } from "@/shared/ui";
import type { SharedScheduleEvaluation } from "../api/scheduleSchemas";
import type { plansMessages } from "../locales/messages";

type PlansMessages = (typeof plansMessages)["vi"];

function formatVnd(amount: number | null): string {
  if (amount === null) return "—";
  return `${new Intl.NumberFormat("vi-VN").format(amount)} ₫`;
}

export interface SharedEditReviewDialogProps {
  open: boolean;
  copy: PlansMessages;
  evaluation: SharedScheduleEvaluation | null;
  previousTotalVnd: number | null;
  isSubmitting: boolean;
  onClose: () => void;
  onConfirm: () => void;
}

export function SharedEditReviewDialog({
  open,
  copy,
  evaluation,
  previousTotalVnd,
  isSubmitting,
  onClose,
  onConfirm,
}: SharedEditReviewDialogProps) {
  useEffect(() => {
    if (!open) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !isSubmitting) {
        onClose();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [open, isSubmitting, onClose]);

  if (!open || !evaluation) return null;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={copy.sharedEditReviewTitle}
      className="fixed inset-0 z-50 grid place-items-center bg-black/50 p-4"
    >
      <div className="max-h-[90vh] w-full max-w-lg space-y-4 overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 shadow-lg">
        <h2 className="text-lg font-bold">{copy.sharedEditReviewTitle}</h2>

        {previousTotalVnd !== null && (
          <div
            role="alert"
            className="space-y-1 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)] p-3 text-sm"
          >
            <p className="font-semibold">
              {copy.sharedEditReviewChangedBanner}
            </p>
            <p>
              {copy.sharedEditPreviousTotal}: {formatVnd(previousTotalVnd)}
            </p>
            <p className="font-semibold">
              {copy.sharedEditRevisedTotal}: {formatVnd(evaluation.totalVnd)}
            </p>
          </div>
        )}

        <div className="space-y-1 rounded-[var(--radius-control)] bg-[var(--soft)] p-3 text-sm">
          <p className="font-semibold">
            {copy.sharedEditTotalLabel}: {formatVnd(evaluation.totalVnd)}
          </p>
          {evaluation.participants.map((p) => (
            <p key={p.participantId} className="flex justify-between">
              <span>{p.displayName}</span>
              <span>{formatVnd(p.estimateVnd)}</span>
            </p>
          ))}
        </div>

        {evaluation.warnings.length > 0 && (
          <div className="space-y-1 text-sm">
            <h3 className="font-semibold">{copy.sharedEditWarningsHeading}</h3>
            <ul className="list-disc space-y-1 pl-4">
              {evaluation.warnings.map((w, idx) => (
                <li key={`${w.code}-${idx}`}>{w.message}</li>
              ))}
            </ul>
          </div>
        )}

        <div className="flex flex-wrap justify-end gap-2 pt-2">
          <Button
            type="button"
            variant="secondary"
            disabled={isSubmitting}
            onClick={onClose}
          >
            {copy.sharedEditBackToEditing}
          </Button>
          <Button type="button" disabled={isSubmitting} onClick={onConfirm}>
            {isSubmitting
              ? copy.sharedEditUpdating
              : copy.sharedEditConfirmUpdate}
          </Button>
        </div>
      </div>
    </div>
  );
}
