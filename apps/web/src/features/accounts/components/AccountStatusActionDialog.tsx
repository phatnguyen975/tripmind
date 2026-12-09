import { X } from "lucide-react";
import { useEffect, useId, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import {
  getManagedAccountDetail,
  useReactivateManagedAccountMutation,
  useSuspendManagedAccountMutation,
} from "../api/adminAccountsApi";
import { adminAccountsMessages } from "../locales/adminAccountsMessages";
import {
  describeAdminAccountProblem,
  reactivateReasonSchema,
  suspendReasonSchema,
  type ManagedAccountDetail,
  type ManagedAccountSummary,
} from "../model/adminAccountsSchema";

export type AccountActionMode = "suspend" | "reactivate";

export interface AccountStatusActionDialogProps {
  httpClient: HttpClient;
  target: ManagedAccountSummary | null;
  mode: AccountActionMode | null;
  triggerRef: React.RefObject<HTMLButtonElement | null>;
  onClose: () => void;
  onSuccess: (detail: ManagedAccountDetail, mode: AccountActionMode) => void;
  onConflict: (
    refreshed: ManagedAccountDetail | null,
    kind: "already_suspended" | "not_suspended",
  ) => void;
}

export function AccountStatusActionDialog({
  httpClient,
  target,
  mode,
  triggerRef,
  onClose,
  onSuccess,
  onConflict,
}: AccountStatusActionDialogProps) {
  const { locale } = useLocale();
  const copy = adminAccountsMessages[locale];
  const titleId = useId();
  const descriptionId = useId();
  const textareaId = useId();
  const errorId = useId();
  const textareaRef = useRef<HTMLTextAreaElement>(null);

  const [reason, setReason] = useState("");
  const [errorMessage, setErrorMessage] = useState<string | null>(null);

  const suspendMutation = useSuspendManagedAccountMutation(httpClient);
  const reactivateMutation = useReactivateManagedAccountMutation(httpClient);
  const isSubmitting =
    suspendMutation.isPending || reactivateMutation.isPending;

  useEffect(() => {
    if (!target || !mode) return;
    textareaRef.current?.focus();
  }, [target, mode]);

  useEffect(() => {
    if (!target || !mode) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && !isSubmitting) {
        event.preventDefault();
        onClose();
        triggerRef.current?.focus();
      }
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [target, mode, isSubmitting, onClose, triggerRef]);

  if (!target || !mode) return null;

  const handleClose = () => {
    if (isSubmitting) return;
    setReason("");
    setErrorMessage(null);
    onClose();
    triggerRef.current?.focus();
  };

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    setErrorMessage(null);

    if (mode === "suspend") {
      const parsed = suspendReasonSchema.safeParse(reason);
      if (!parsed.success) {
        setErrorMessage(
          reason.trim().length === 0
            ? copy.modal.reasonRequired
            : copy.modal.reasonTooLong,
        );
        return;
      }
    } else {
      const parsed = reactivateReasonSchema.safeParse(reason);
      if (!parsed.success) {
        setErrorMessage(copy.modal.reasonTooLong);
        return;
      }
    }

    try {
      const detail =
        mode === "suspend"
          ? await suspendMutation.mutateAsync({
              accountId: target.accountId,
              reason,
            })
          : await reactivateMutation.mutateAsync({
              accountId: target.accountId,
              reason,
            });
      setReason("");
      setErrorMessage(null);
      onSuccess(detail, mode);
    } catch (error) {
      const described = describeAdminAccountProblem(error);
      if (
        described.kind === "already_suspended" ||
        described.kind === "not_suspended"
      ) {
        const refreshed = await getManagedAccountDetail(
          httpClient,
          target.accountId,
        ).catch(() => null);
        setReason("");
        setErrorMessage(null);
        onConflict(refreshed, described.kind);
        return;
      }
      if (described.kind === "invalid_input" && described.detail) {
        setErrorMessage(described.detail);
        return;
      }
      setErrorMessage(copy.feedback.actionFailed);
    }
  };

  const isSuspend = mode === "suspend";
  const title = isSuspend
    ? copy.modal.suspendTitle(target.displayName)
    : copy.modal.reactivateTitle(target.displayName);
  const description = isSuspend
    ? copy.modal.suspendDescription
    : copy.modal.reactivateDescription;
  const label = isSuspend
    ? copy.modal.suspendReasonLabel
    : copy.modal.reactivateReasonLabel;
  const placeholder = isSuspend
    ? copy.modal.suspendReasonPlaceholder
    : copy.modal.reactivateReasonPlaceholder;

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
      onClick={(event) => {
        if (event.target === event.currentTarget) {
          handleClose();
        }
      }}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={titleId}
        aria-describedby={descriptionId}
        className="w-full max-w-lg rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 shadow-[var(--overlay-shadow)]"
      >
        <div className="flex items-center justify-between gap-4">
          <h2 id={titleId} className="text-lg font-bold text-[var(--text)]">
            {title}
          </h2>
          <button
            type="button"
            aria-label={copy.modal.closeLabel}
            onClick={handleClose}
            disabled={isSubmitting}
            className="inline-flex h-11 w-11 shrink-0 cursor-pointer items-center justify-center rounded-full text-[var(--muted)] hover:bg-[var(--soft)]"
          >
            <X size={18} aria-hidden="true" />
          </button>
        </div>

        <p id={descriptionId} className="mt-2 text-sm text-[var(--muted)]">
          {description}
        </p>

        <form onSubmit={(e) => void handleSubmit(e)} className="mt-4 space-y-4">
          <div>
            <label
              htmlFor={textareaId}
              className="mb-1 block text-sm font-semibold text-[var(--text)]"
            >
              {label}
              {isSuspend ? (
                <span className="ml-1 text-[var(--error)]" aria-hidden="true">
                  *
                </span>
              ) : null}
            </label>
            <textarea
              id={textareaId}
              ref={textareaRef}
              rows={3}
              value={reason}
              onChange={(event) => {
                setReason(event.target.value);
                if (errorMessage) setErrorMessage(null);
              }}
              placeholder={placeholder}
              aria-invalid={errorMessage ? "true" : undefined}
              aria-describedby={errorMessage ? errorId : undefined}
              className="w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 py-2 text-sm text-[var(--text)] placeholder:text-[var(--muted)] focus:border-transparent focus:ring-2 focus:ring-[var(--action)] focus:outline-none"
            />
            {errorMessage ? (
              <p
                id={errorId}
                className="mt-1 text-xs font-medium text-[var(--error)]"
              >
                {errorMessage}
              </p>
            ) : null}
          </div>

          <div className="flex flex-wrap justify-end gap-2">
            <Button
              type="button"
              variant="secondary"
              onClick={handleClose}
              disabled={isSubmitting}
            >
              {copy.modal.cancel}
            </Button>
            <Button type="submit" variant="primary" disabled={isSubmitting}>
              {isSubmitting
                ? isSuspend
                  ? copy.modal.suspending
                  : copy.modal.reactivating
                : isSuspend
                  ? copy.modal.suspendConfirm
                  : copy.modal.reactivateConfirm}
            </Button>
          </div>
        </form>
      </div>
    </div>
  );
}
