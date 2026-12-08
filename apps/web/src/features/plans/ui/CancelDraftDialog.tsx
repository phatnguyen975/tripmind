import { Dialog } from "radix-ui";
import { useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "../model/planningProblem";

export type CancelOutcome = "cancelled" | "alreadyClosed";

interface Props {
  /** Names the draft for assistive technology, after the visible label. */
  description: string;
  onCancel: () => Promise<unknown>;
  /** The draft left the list; focus moves elsewhere because this card goes. */
  onClosed: (outcome: CancelOutcome) => void;
  /** A failure that changes the session, such as a denial or an expiry. */
  onSessionProblem: (problem: PlanningProblem) => void;
}

export function CancelDraftDialog({
  description,
  onCancel,
  onClosed,
  onSessionProblem,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const closedRef = useRef(false);
  const content = useRef<HTMLDivElement>(null);

  const changeOpen = (next: boolean) => {
    if (busy) return;
    setOpen(next);
    if (next) setFailed(false);
  };

  const confirm = async () => {
    setBusy(true);
    setFailed(false);
    let outcome: CancelOutcome | null = null;
    try {
      await onCancel();
      outcome = "cancelled";
    } catch (error) {
      const problem = describePlanningProblem(error);
      if (problem.kind === "sessionClosed") outcome = "alreadyClosed";
      else if (
        problem.kind === "accessDenied" ||
        problem.kind === "unauthenticated"
      ) {
        setBusy(false);
        setOpen(false);
        onSessionProblem(problem);
        return;
      } else setFailed(true);
    }
    setBusy(false);
    if (outcome) {
      closedRef.current = true;
      setOpen(false);
      onClosed(outcome);
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={changeOpen}>
      <Dialog.Trigger asChild>
        <Button
          data-cancel-draft
          variant="destructive"
          aria-label={`${copy.cancelDraft} · ${description}`}
        >
          {copy.cancelDraft}
        </Button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
        <Dialog.Content
          ref={content}
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            content.current
              ?.querySelector<HTMLButtonElement>("[data-keep]")
              ?.focus();
          }}
          onCloseAutoFocus={(event) => {
            // The card is gone; the page moves focus instead of the trigger.
            if (!closedRef.current) return;
            closedRef.current = false;
            event.preventDefault();
          }}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-xl font-bold">
              {copy.cancelDraftTitle}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button aria-label={copy.close} variant="ghost" disabled={busy}>
                ×
              </Button>
            </Dialog.Close>
          </div>
          <div className="mt-5 space-y-4">
            <Dialog.Description>{copy.cancelDraftBody}</Dialog.Description>
            {failed && (
              <p role="alert" className="text-[var(--error)]">
                {copy.cancelError}
              </p>
            )}
            <div className="flex flex-wrap justify-end gap-2">
              <Dialog.Close asChild>
                <Button data-keep disabled={busy}>
                  {copy.keepDraft}
                </Button>
              </Dialog.Close>
              <Button
                variant="destructive"
                disabled={busy}
                onClick={() => void confirm()}
              >
                {busy ? copy.cancelling : copy.confirmCancel}
              </Button>
            </div>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
