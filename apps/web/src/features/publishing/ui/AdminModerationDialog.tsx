import { useEffect, useId, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  approvePromotion,
  rejectPromotion,
  removePromotion,
} from "../api/publishingApi";
import type { AdminPromotionDetail } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { describePublishingProblem } from "../model/publishingProblem";

export type ModerationActionKind = "approve" | "reject" | "remove";

export interface AdminModerationDialogProps {
  open: boolean;
  action: ModerationActionKind | null;
  postId: string;
  revision: number;
  client: HttpClient;
  onClose: () => void;
  onSuccess: (updated: AdminPromotionDetail) => void;
  onStaleRevision: (current: AdminPromotionDetail) => void;
  onConflictError: (kind: "ownerSuspended" | "stateConflict") => void;
}

export function AdminModerationDialog({
  open,
  action,
  postId,
  revision,
  client,
  onClose,
  onSuccess,
  onStaleRevision,
  onConflictError,
}: AdminModerationDialogProps) {
  const { locale } = useLocale();
  const adminM = publishingMessages[locale].adminModeration;
  const dialogRef = useRef<HTMLDialogElement>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);
  const titleId = useId();
  const reasonId = useId();

  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    const dialog = dialogRef.current;
    if (!dialog) return;

    if (open && action) {
      previousFocusRef.current =
        document.activeElement instanceof HTMLElement
          ? document.activeElement
          : null;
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
      previousFocusRef.current?.focus();
    }
  }, [open, action]);

  if (!action) return null;

  const isReasonRequired = action === "reject" || action === "remove";

  const copy = {
    approve: {
      title: adminM.approveTitle,
      description: adminM.approveDescription,
      reasonLabel: adminM.approveReasonLabel,
      confirm: adminM.approveConfirm,
      submitting: adminM.approving,
    },
    reject: {
      title: adminM.rejectTitle,
      description: adminM.rejectDescription,
      reasonLabel: adminM.rejectReasonLabel,
      confirm: adminM.rejectConfirm,
      submitting: adminM.rejecting,
    },
    remove: {
      title: adminM.removeTitle,
      description: adminM.removeDescription,
      reasonLabel: adminM.removeReasonLabel,
      confirm: adminM.removeConfirm,
      submitting: adminM.removing,
    },
  }[action];

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault();
    const trimmed = reason.trim();
    if (isReasonRequired && trimmed.length === 0) {
      setError(adminM.reasonRequired);
      return;
    }
    if (trimmed.length > 500) {
      setError(adminM.reasonTooLong);
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      let updated: AdminPromotionDetail;
      if (action === "approve") {
        updated = await approvePromotion(client, {
          postId,
          revision,
          reason: trimmed.length > 0 ? trimmed : null,
        });
      } else if (action === "reject") {
        updated = await rejectPromotion(client, {
          postId,
          revision,
          reason: trimmed,
        });
      } else {
        updated = await removePromotion(client, {
          postId,
          revision,
          reason: trimmed,
        });
      }
      onSuccess(updated);
    } catch (err) {
      const problem = describePublishingProblem(err);
      if (problem.kind === "staleAdminPromotion") {
        onStaleRevision(problem.current);
      } else if (
        problem.kind === "ownerSuspended" ||
        problem.kind === "stateConflict"
      ) {
        onConflictError(problem.kind);
      } else {
        setError(adminM.genericError);
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault();
        if (!submitting) onClose();
      }}
      className="m-auto w-full max-w-md rounded-[var(--radius-card)] border border-[var(--line)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-xl backdrop:bg-black/50"
    >
      <form onSubmit={(e) => void handleSubmit(e)} className="space-y-4">
        <h2 id={titleId} className="text-lg font-bold">
          {copy.title}
        </h2>
        <p className="text-sm text-[var(--muted)]">{copy.description}</p>

        <div className="space-y-1.5">
          <label htmlFor={reasonId} className="block text-sm font-semibold">
            {copy.reasonLabel}
          </label>
          <textarea
            id={reasonId}
            rows={3}
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            placeholder={adminM.reasonPlaceholder}
            className="w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 py-2 text-sm text-[var(--text)]"
          />
        </div>

        {error && (
          <p role="alert" className="text-sm font-medium text-[var(--danger)]">
            {error}
          </p>
        )}

        <div className="flex flex-wrap justify-end gap-2 pt-2">
          <button
            type="button"
            disabled={submitting}
            onClick={onClose}
            className="min-h-[44px] rounded-[var(--radius-control)] border border-[var(--line)] px-4 text-sm font-semibold text-[var(--text)] hover:bg-[var(--soft)] disabled:opacity-50"
          >
            {adminM.cancel}
          </button>
          <button
            type="submit"
            disabled={submitting}
            className={`min-h-[44px] rounded-[var(--radius-control)] px-4 text-sm font-semibold text-white disabled:opacity-50 ${
              action === "approve" ? "bg-[var(--route)]" : "bg-[var(--danger)]"
            }`}
          >
            {submitting ? copy.submitting : copy.confirm}
          </button>
        </div>
      </form>
    </dialog>
  );
}
