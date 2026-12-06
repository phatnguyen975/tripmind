import { Dialog } from "radix-ui";
import { useEffect, useRef, useState, type RefObject } from "react";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { groupMessages } from "./messages";

interface Props {
  isCurrent: () => boolean;
  /** Takes focus after a revocation, because this control then disappears. */
  focusAfterRevoke: RefObject<HTMLElement | null>;
  onOpen?: () => void;
  onAttempt?: () => void;
  onRevoke: () => Promise<void>;
  onRevoked: () => void;
  onDenied: () => void;
  onExpired: () => void;
  onNotFound: () => void;
  onOrganizerRequired: () => void;
  /** The request failed after the dialog was closed. */
  onBackgroundFailure: () => void;
}

const isProblem = (error: unknown, status: number, type: string) =>
  error instanceof ApiError &&
  error.status === status &&
  error.problem.type === `urn:tripmind:problem:${type}`;

export function RevokeInvitationDialog({
  isCurrent,
  focusAfterRevoke,
  onOpen,
  onAttempt,
  onRevoke,
  onRevoked,
  onDenied,
  onExpired,
  onNotFound,
  onOrganizerRequired,
  onBackgroundFailure,
}: Props) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  const content = useRef<HTMLDivElement>(null);
  const openRef = useRef(false);
  const revokedRef = useRef(false);
  const mountedRef = useRef(false);
  const pendingRef = useRef(false);
  const generation = useRef(0);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      openRef.current = false;
    };
  }, []);
  const changeOpen = (next: boolean) => {
    generation.current++;
    openRef.current = next;
    setOpen(next);
    if (next) {
      onOpen?.();
      setFailed(false);
    }
  };
  const perform = async () => {
    if (pendingRef.current) return;
    pendingRef.current = true;
    setBusy(true);
    setFailed(false);
    onAttempt?.();
    const currentGeneration = generation.current;
    try {
      await onRevoke();
      if (!mountedRef.current || !isCurrent()) return;
      if (openRef.current && generation.current === currentGeneration) {
        revokedRef.current = true;
        changeOpen(false);
      }
      onRevoked();
    } catch (error) {
      if (!mountedRef.current || !isCurrent()) return;
      const stillOpen =
        openRef.current && generation.current === currentGeneration;
      if (isProblem(error, 403, "access-denied")) {
        changeOpen(false);
        onDenied();
      } else if (error instanceof ApiError && error.status === 401) {
        changeOpen(false);
        onExpired();
      } else if (error instanceof ApiError && error.status === 404) {
        changeOpen(false);
        onNotFound();
      } else if (isProblem(error, 403, "organizer-required")) {
        changeOpen(false);
        onOrganizerRequired();
      } else if (stillOpen) {
        setFailed(true);
      } else {
        onBackgroundFailure();
      }
    } finally {
      pendingRef.current = false;
      if (mountedRef.current) setBusy(false);
    }
  };
  return (
    <Dialog.Root open={open} onOpenChange={changeOpen}>
      <Dialog.Trigger asChild>
        <Button variant="destructive">{copy.revokeLink}</Button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
        <Dialog.Content
          ref={content}
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            content.current
              ?.querySelector<HTMLButtonElement>("[data-cancel]")
              ?.focus();
          }}
          onCloseAutoFocus={(event) => {
            if (!revokedRef.current) return;
            revokedRef.current = false;
            event.preventDefault();
            focusAfterRevoke.current?.focus();
          }}
          aria-describedby={undefined}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-xl font-bold">
              {copy.revokeTitle}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button aria-label={copy.close} variant="ghost">
                ×
              </Button>
            </Dialog.Close>
          </div>
          <div className="mt-5 space-y-4">
            <p>{copy.revokeCopy}</p>
            {failed && (
              <p role="alert" className="text-[var(--error)]">
                {copy.revokeError}
              </p>
            )}
            <div className="flex flex-wrap justify-end gap-2">
              <Dialog.Close asChild>
                <Button data-cancel>{copy.cancel}</Button>
              </Dialog.Close>
              <Button
                variant="destructive"
                disabled={busy}
                onClick={() => void perform()}
              >
                {busy ? copy.revoking : copy.revokeConfirm}
              </Button>
            </div>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
