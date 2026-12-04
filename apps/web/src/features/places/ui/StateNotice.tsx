import { useEffect, useId, useRef } from "react";
import { Button } from "@/shared/ui";
import type { PlaceMessages } from "../locales/messages";
import type { PlacesFailureKind } from "../api/placesApi";

export interface StateNoticeProps {
  kind: PlacesFailureKind;
  messages: PlaceMessages;
  onAction: () => void;
  /** Move focus to the notice when it appears, for a notice that replaces Show more. */
  focusOnMount?: boolean;
}

const copy = (kind: PlacesFailureKind, messages: PlaceMessages) =>
  ({
    stale: {
      title: messages.staleTitle,
      body: messages.staleCopy,
      action: messages.reloadFirst,
    },
    unavailable: {
      title: messages.unavailableTitle,
      body: messages.unavailableCopy,
      action: messages.retry,
    },
    error: {
      title: messages.errorTitle,
      body: messages.errorCopy,
      action: messages.retry,
    },
  })[kind];

const toneClasses: Record<PlacesFailureKind, string> = {
  stale: "border-[var(--pending)] bg-[var(--pending-surface)]",
  unavailable: "border-[var(--pending)] bg-[var(--pending-surface)]",
  error: "border-[var(--error)] bg-[var(--error-surface)]",
};

/**
 * A recoverable state of Discover. Stale notices offer to start again; the
 * others offer to try the failed request again.
 */
export function StateNotice({
  kind,
  messages,
  onAction,
  focusOnMount = false,
}: StateNoticeProps) {
  const titleId = useId();
  const ref = useRef<HTMLDivElement>(null);
  const text = copy(kind, messages);

  useEffect(() => {
    if (focusOnMount) ref.current?.focus();
  }, [focusOnMount]);

  return (
    <div
      ref={ref}
      role="group"
      aria-labelledby={titleId}
      tabIndex={-1}
      className={`space-y-2 rounded-[var(--radius-surface)] border-s-4 p-4 text-[var(--text)] ${toneClasses[kind]}`}
    >
      <h3 id={titleId} className="text-lg font-bold">
        {text.title}
      </h3>
      <p>{text.body}</p>
      <Button onClick={onAction}>{text.action}</Button>
    </div>
  );
}
