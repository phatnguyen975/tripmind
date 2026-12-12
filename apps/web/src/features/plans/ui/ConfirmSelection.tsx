import { useCallback, useId, useRef } from "react";
import { Link } from "react-router";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import type { ConfirmNotice } from "../model/useAgentConfirmation";

interface Props {
  sessionId: string;
  /** The saved selection was confirmed. */
  confirmed: boolean;
  /** Whether the Confirm control is in place, actionable or not. */
  shown: boolean;
  /** The control stays focusable while it cannot act. */
  held: boolean;
  pending: boolean;
  notice: ConfirmNotice | null;
  onConfirm: () => void;
}

/** The state of the saved selection and the action that confirms it. */
export function ConfirmSelection({
  sessionId,
  confirmed,
  shown,
  held,
  pending,
  notice,
  onConfirm,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const stateId = useId();
  const confirmRef = useRef<HTMLButtonElement>(null);
  const stateRef = useRef<HTMLParagraphElement>(null);
  // A replaced run takes the control away, which must not drop its focus.
  const attachConfirm = useCallback((button: HTMLButtonElement | null) => {
    confirmRef.current = button;
    return () => {
      if (button === document.activeElement) stateRef.current?.focus();
      confirmRef.current = null;
    };
  }, []);

  const noticeText: Record<ConfirmNotice, string> = {
    stale: copy.confirmStale,
    notConfirmable: copy.confirmNotConfirmable,
    inputsChanged: copy.confirmInputsChanged,
    runLimit: copy.selectionRunLimit,
    sessionClosed: copy.confirmSessionClosed,
    busy: copy.confirmBusy,
    failed: copy.confirmFailed,
  };
  /** Try again goes away with its notice, so focus moves to Confirm first. */
  const retry = () => {
    confirmRef.current?.focus();
    onConfirm();
  };
  const action =
    notice === "busy" || notice === "failed" ? (
      <Button onClick={retry}>{copy.tryAgain}</Button>
    ) : notice === "inputsChanged" ? (
      <Link
        to={`/plans/${encodeURIComponent(sessionId)}`}
        className="inline-flex min-h-11 items-center font-semibold underline underline-offset-4"
      >
        {copy.confirmStartNew}
      </Link>
    ) : undefined;

  return (
    <div className="space-y-3">
      <p id={stateId} ref={stateRef} tabIndex={-1} className="font-bold">
        {confirmed ? copy.selectionConfirmed : copy.selectionUnconfirmed}
      </p>
      {notice && (
        <FeedbackBanner
          tone="error"
          message={noticeText[notice]}
          action={action}
        />
      )}
      {shown && (
        <Button
          ref={attachConfirm}
          variant="primary"
          aria-describedby={stateId}
          aria-disabled={held || undefined}
          className="w-full aria-disabled:cursor-not-allowed aria-disabled:opacity-55"
          onClick={() => {
            if (!held) onConfirm();
          }}
        >
          {pending ? copy.confirmSending : copy.confirmAction}
        </Button>
      )}
    </div>
  );
}
