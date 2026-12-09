import { Dialog } from "radix-ui";
import { useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner } from "@/shared/ui";
import { useRevokeBusinessInvitationMutation } from "../api/businessInvitationsApi";
import { businessInvitationMessages } from "../locales/businessInvitationsMessages";
import {
  describeBusinessInvitationProblem,
  type BusinessInvitationSummary,
} from "../model/businessInvitationsSchema";

export interface RevokeInvitationDialogProps {
  httpClient: HttpClient;
  target: BusinessInvitationSummary | null;
  onOpenChange: (open: boolean) => void;
  onRevoked: (summary: BusinessInvitationSummary) => void;
}

export function RevokeInvitationDialog({
  httpClient,
  target,
  onOpenChange,
  onRevoked,
}: RevokeInvitationDialogProps) {
  const { locale } = useLocale();
  const copy = businessInvitationMessages[locale];
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const mutation = useRevokeBusinessInvitationMutation(httpClient);

  const handleOpenChange = (next: boolean) => {
    if (mutation.isPending) return;
    if (!next) setErrorMsg(null);
    onOpenChange(next);
  };

  const handleConfirm = async () => {
    if (!target) return;
    setErrorMsg(null);
    try {
      const updated = await mutation.mutateAsync(target.accountId);
      onOpenChange(false);
      onRevoked(updated);
    } catch (error) {
      const problem = describeBusinessInvitationProblem(error);
      if (problem.kind === "invitationNotOpen") {
        setErrorMsg(copy.revokeNotOpen);
      } else if (problem.kind === "notFound") {
        setErrorMsg(copy.accountNotFound);
      } else {
        setErrorMsg(copy.genericSubmitError);
      }
    }
  };

  return (
    <Dialog.Root open={Boolean(target)} onOpenChange={handleOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50 backdrop-blur-xs" />
        <Dialog.Content
          aria-modal="true"
          className="fixed top-1/2 left-1/2 z-50 w-[min(92vw,28rem)] -translate-x-1/2 -translate-y-1/2 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 shadow-xl focus:outline-none"
        >
          <Dialog.Title className="text-lg font-bold text-[var(--text)]">
            {copy.revokeModalTitle}
          </Dialog.Title>
          <Dialog.Description className="mt-2 text-sm text-[var(--muted)]">
            {target ? copy.revokeModalBody(target.displayName) : ""}
          </Dialog.Description>

          {errorMsg ? (
            <div className="mt-3">
              <FeedbackBanner tone="error" message={errorMsg} />
            </div>
          ) : null}

          <div className="mt-5 flex flex-wrap justify-end gap-2">
            <Dialog.Close asChild>
              <Button
                type="button"
                variant="secondary"
                disabled={mutation.isPending}
              >
                {copy.cancelButton}
              </Button>
            </Dialog.Close>
            <Button
              type="button"
              variant="destructive"
              disabled={mutation.isPending}
              onClick={() => void handleConfirm()}
            >
              {mutation.isPending ? copy.revoking : copy.confirmRevokeButton}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
