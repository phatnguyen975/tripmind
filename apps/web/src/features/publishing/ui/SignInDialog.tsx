import { X } from "lucide-react";
import { Dialog } from "radix-ui";
import type { RefObject } from "react";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { publishingMessages } from "../locales/messages";

interface Props {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onSignIn: () => void;
  /** The control that opened the dialog, which takes focus back on close. */
  trigger: RefObject<HTMLElement | null>;
}

/**
 * Offers sign-in to a signed-out traveler who chose to like, comment or
 * share. Closing it keeps the page usable without signing in.
 */
export function SignInDialog({ open, onOpenChange, onSignIn, trigger }: Props) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
        <Dialog.Content
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            trigger.current?.focus();
          }}
          // A short viewport or enlarged text scrolls the dialog itself, so
          // every control stays reachable.
          className="fixed top-1/2 left-1/2 z-50 max-h-[calc(100dvh-2rem)] w-[min(92vw,28rem)] -translate-x-1/2 -translate-y-1/2 space-y-4 overflow-y-auto rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 shadow-[var(--overlay-shadow)]"
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-lg font-bold">
              {copy.signInPromptTitle}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button variant="ghost" aria-label={copy.close}>
                <X size={20} aria-hidden="true" />
              </Button>
            </Dialog.Close>
          </div>
          <Dialog.Description>{copy.signInPromptBody}</Dialog.Description>
          <div className="flex flex-wrap justify-end gap-3">
            <Dialog.Close asChild>
              <Button>{copy.notNow}</Button>
            </Dialog.Close>
            <Button variant="primary" onClick={onSignIn}>
              {copy.signIn}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
