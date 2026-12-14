import { Dialog } from "radix-ui";
import {
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import type {
  AdoptNotice,
  ResultAdoptionControls,
} from "../model/useResultAdoption";

const linkClass =
  "inline-flex min-h-11 items-center font-semibold underline underline-offset-4";

interface Props {
  sessionId: string;
  /** The reviewed result can replace the draft. */
  offered: boolean;
  /** An adopted result is in the draft, so the workspace can edit it. */
  editable: boolean;
  /** Another write of this run is in flight. */
  held: boolean;
  controls: ResultAdoptionControls;
  /** Sends the reviewed revisions. */
  onConfirm: (resultRevision: number) => Promise<void>;
  /** The result that the dialog asks about. */
  resultRevision: number | null;
}

/**
 * Replacing the draft with a checked result that has violations: the offer,
 * the dialog that explains it and what became of the request. It stays
 * mounted so that focus has a place when its controls go away.
 */
export function ResultAdoption({
  sessionId,
  offered,
  editable,
  held,
  controls,
  onConfirm,
  resultRevision,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const box = useRef<HTMLDivElement>(null);
  // The revision shown when the dialog opened is the one reviewed.
  const [reviewed, setReviewed] = useState<number | null>(null);
  const { pending, notice } = controls;
  const planner = `/plans/${encodeURIComponent(sessionId)}`;
  const messages: Record<AdoptNotice, string> = {
    applied: copy.adoptApplied,
    draftChanged: copy.adoptDraftChanged,
    resultChanged: copy.adoptResultChanged,
    notEditable: copy.adoptNotEditable,
    sessionClosed: copy.adoptSessionClosed,
    failed: copy.adoptFailed,
    unconfirmed: copy.adoptUnconfirmed,
  };

  const confirm = async () => {
    if (pending || reviewed === null) return;
    await onConfirm(reviewed);
    setReviewed(null);
  };

  return (
    <div ref={box} tabIndex={-1} className="space-y-3">
      {notice && (
        <FeedbackBanner
          tone={notice === "applied" ? "success" : "error"}
          message={messages[notice]}
          action={
            notice === "draftChanged" ? (
              <Link to={planner} className={linkClass}>
                {copy.adoptReviewDraft}
              </Link>
            ) : notice === "unconfirmed" ? (
              // The button goes once the check succeeds.
              <KeepsFocus fallback={box}>
                <Button
                  aria-disabled={pending || undefined}
                  onClick={() => void controls.check()}
                >
                  {copy.agentCheckAgain}
                </Button>
              </KeepsFocus>
            ) : undefined
          }
        />
      )}
      <Dialog.Root
        open={reviewed !== null}
        onOpenChange={(next) => {
          if (pending) return;
          if (next) controls.clear();
          setReviewed(next ? resultRevision : null);
        }}
      >
        {(offered || pending) && notice !== "unconfirmed" && (
          <Dialog.Trigger asChild>
            <Button
              data-adopt
              variant="primary"
              aria-disabled={held || undefined}
              className="aria-disabled:cursor-not-allowed aria-disabled:opacity-55"
              onClick={(event) => {
                if (held) event.preventDefault();
              }}
            >
              {copy.adoptAction}
            </Button>
          </Dialog.Trigger>
        )}
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
          <Dialog.Content
            onCloseAutoFocus={(event) => {
              // The trigger may be gone with the offer.
              if (box.current?.querySelector("[data-adopt]")) return;
              event.preventDefault();
              box.current?.focus();
            }}
            onEscapeKeyDown={(event) => {
              if (pending) event.preventDefault();
            }}
            onInteractOutside={(event) => {
              if (pending) event.preventDefault();
            }}
            className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-[min(1.5rem,5vw)] text-[var(--text)] shadow-[var(--overlay-shadow)]"
          >
            {/* A narrow dialog puts the close button above the title; wrap-reverse
                makes `items-end` the top edge. */}
            <div className="flex flex-wrap-reverse items-end gap-3">
              <Dialog.Title className="flex-1 text-xl font-bold">
                {copy.adoptTitle}
              </Dialog.Title>
              <Dialog.Close asChild>
                <Button
                  aria-label={copy.close}
                  variant="ghost"
                  className="ml-auto"
                  disabled={pending}
                >
                  ×
                </Button>
              </Dialog.Close>
            </div>
            <div className="mt-5 space-y-4">
              <Dialog.Description>{copy.adoptBody}</Dialog.Description>
              <div className="flex flex-wrap justify-end gap-2">
                <Dialog.Close asChild>
                  <Button disabled={pending}>{copy.adoptCancel}</Button>
                </Dialog.Close>
                <Button
                  variant="primary"
                  aria-disabled={pending || undefined}
                  className="aria-disabled:cursor-not-allowed aria-disabled:opacity-55"
                  onClick={() => void confirm()}
                >
                  {pending ? copy.adoptSending : copy.adoptConfirm}
                </Button>
              </div>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
      {editable && (
        <p>
          <Link to={planner} className={`${linkClass} text-[var(--route)]`}>
            {copy.resultEdit}
          </Link>
        </p>
      )}
    </div>
  );
}

/** Moves focus to the fallback when its content goes away holding it. */
function KeepsFocus({
  fallback,
  children,
}: {
  fallback: RefObject<HTMLElement | null>;
  children: ReactNode;
}) {
  const content = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const shown = content.current!;
    const target = fallback.current;
    return () => {
      if (shown.contains(document.activeElement)) target?.focus();
    };
  }, [fallback]);
  return <div ref={content}>{children}</div>;
}
