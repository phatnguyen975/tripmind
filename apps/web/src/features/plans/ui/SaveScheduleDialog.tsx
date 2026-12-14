import { Dialog } from "radix-ui";
import { useEffect, useRef } from "react";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import { reviewEvaluation } from "../model/evaluationReview";
import type { PlanningDraft } from "../api/planningSchemas";
import type { SaveDialog, SaveStatus } from "../model/useScheduleSave";
import { NoteItem } from "./NoteList";
import { ReviewFigures } from "./ReviewFigures";

interface Props {
  dialog: SaveDialog | null;
  status: SaveStatus;
  draft: PlanningDraft;
  /** The group a group schedule is shared with; null for an individual trip. */
  groupName: string | null;
  onConfirm: () => void;
  onCancel: () => void;
  /** Where focus goes once the dialog has closed. */
  onCloseAutoFocus: (event: Event) => void;
}

/**
 * The modal review before Save, and the confirmation of a changed estimate.
 * Both show the amounts the creator is about to save.
 */
export function SaveScheduleDialog({
  dialog,
  status,
  draft,
  groupName,
  onConfirm,
  onCancel,
  onCloseAutoFocus,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const title = useRef<HTMLHeadingElement>(null);
  const content = useRef<HTMLDivElement>(null);
  const busy = status === "saving";
  const stage = dialog?.stage ?? null;

  // The confirmation replaces the review in the same dialog.
  useEffect(() => {
    if (stage === "changed") title.current?.focus();
  }, [stage]);

  // After a failure the dialog stays, and focus goes back to the action.
  useEffect(() => {
    if (
      status === "unavailable" ||
      status === "error" ||
      status === "keyReused"
    ) {
      content.current?.querySelector<HTMLElement>("[data-confirm]")?.focus();
    }
  }, [status]);

  const review = dialog
    ? reviewEvaluation({
        evaluationStatus: "available",
        evaluation: dialog.evaluation,
        draft,
      })
    : null;
  const changed = stage === "changed";
  const failure =
    status === "unavailable"
      ? copy.saveDialogUnavailable
      : status === "error"
        ? copy.saveDialogError
        : status === "keyReused"
          ? copy.saveDialogKeyReused
          : null;
  const retry = status === "unavailable" || status === "error";

  return (
    <Dialog.Root
      open={dialog !== null}
      onOpenChange={(next) => {
        if (!next && !busy) onCancel();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
        <Dialog.Content
          ref={content}
          onCloseAutoFocus={onCloseAutoFocus}
          onEscapeKeyDown={(event) => {
            if (busy) event.preventDefault();
          }}
          onInteractOutside={(event) => {
            if (busy) event.preventDefault();
          }}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(36rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-[min(1.5rem,5vw)] text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
          {/* A narrow dialog puts the close button above the title; wrap-reverse
              makes `items-end` the top edge. */}
          <div className="flex flex-wrap-reverse items-end gap-3">
            <Dialog.Title
              ref={title}
              tabIndex={-1}
              className="flex-1 text-xl font-bold"
            >
              {changed ? copy.saveChangedTitle : copy.saveDialogTitle}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button
                aria-label={copy.close}
                variant="ghost"
                className="ml-auto"
                disabled={busy}
              >
                ×
              </Button>
            </Dialog.Close>
          </div>
          {review && (
            <div className="mt-5 space-y-4">
              <Dialog.Description>
                {changed ? copy.saveChangedBody : copy.saveDialogBody}
              </Dialog.Description>
              {!changed && groupName !== null && (
                <p className="font-semibold">
                  {copy.saveDialogGroup.replace("{name}", groupName)}
                </p>
              )}
              <ReviewFigures review={review} />
              {review.warnings.length > 0 && (
                <div className="space-y-2">
                  <h3 className="font-bold">
                    {copy.reviewWarningsHeading.replace(
                      "{count}",
                      String(review.warnings.length),
                    )}
                  </h3>
                  <ul className="space-y-2">
                    {review.warnings.map((note, index) => (
                      <NoteItem key={index} note={note} kind="warning" />
                    ))}
                  </ul>
                </div>
              )}
              {failure && (
                <p role="alert" className="font-medium text-[var(--error)]">
                  {failure}
                </p>
              )}
              <div className="flex flex-wrap justify-end gap-2">
                <Button disabled={busy} onClick={onCancel}>
                  {copy.saveDialogCancel}
                </Button>
                <Button
                  data-confirm
                  variant="primary"
                  disabled={busy}
                  onClick={onConfirm}
                >
                  {busy
                    ? copy.saveDialogSaving
                    : retry
                      ? copy.tryAgain
                      : changed
                        ? copy.saveChangedConfirm
                        : copy.saveDialogConfirm}
                </Button>
              </div>
            </div>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
