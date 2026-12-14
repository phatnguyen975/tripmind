import { X } from "lucide-react";
import { Dialog } from "radix-ui";
import { useRef, type RefObject } from "react";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import type { AgentUsageScope } from "../api/agentUsageLimitsApi";
import { agentLimitsMessages } from "../locales/agentLimitsMessages";

export interface PauseLimitDialogProps {
  scope: AgentUsageScope;
  open: boolean;
  onCancel: () => void;
  onConfirm: () => void;
  /** Takes focus back when the dialog closes, unless a result has it. */
  returnFocus: RefObject<HTMLButtonElement | null>;
}

/** Asks before a limit of 0 refuses every new start of one scope. */
export function PauseLimitDialog({
  scope,
  open,
  onCancel,
  onConfirm,
  returnFocus,
}: PauseLimitDialogProps) {
  const { locale } = useLocale();
  const copy = agentLimitsMessages[locale];
  const cancel = useRef<HTMLButtonElement>(null);

  return (
    <Dialog.Root
      open={open}
      onOpenChange={(next) => {
        if (!next) onCancel();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
        <Dialog.Content
          className="fixed top-1/2 left-1/2 z-50 max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 space-y-4 overflow-y-auto rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]"
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            cancel.current?.focus();
          }}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            // This runs after the close. A quick answer to a confirmed save
            // may already have moved focus to its message.
            if (document.activeElement === document.body) {
              returnFocus.current?.focus();
            }
          }}
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="min-w-0 text-lg font-bold break-words">
              {copy[`pauseTitle.${scope}`]}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button variant="ghost" aria-label={copy.close}>
                <X size={20} aria-hidden="true" />
              </Button>
            </Dialog.Close>
          </div>
          <Dialog.Description>{copy[`pauseBody.${scope}`]}</Dialog.Description>
          <div className="flex flex-wrap justify-end gap-3">
            <Dialog.Close asChild>
              <Button ref={cancel}>{copy.cancel}</Button>
            </Dialog.Close>
            <Button variant="destructive" onClick={onConfirm}>
              {copy[`pauseConfirm.${scope}`]}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
