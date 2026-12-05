import { useEffect, useRef } from "react";
import { Link } from "react-router";
import { Button } from "@/shared/ui";
import type { PlaceDetailsFailureKind } from "../api/placesApi";
import type { PlaceMessages } from "../locales/messages";
import type { DiscoverReturn } from "../model/discoverOrigin";
import { BackToResults } from "./BackToResults";

export interface PlaceStateScreenProps {
  kind: PlaceDetailsFailureKind;
  messages: PlaceMessages;
  /** Where Back to results goes; Not Found links to Discover instead. */
  backTo: { pathname: string; search: string };
  backState: DiscoverReturn;
  retrying: boolean;
  onRetry: () => void;
}

const toneClasses: Record<PlaceDetailsFailureKind, string> = {
  notFound: "border-[var(--line)] bg-[var(--soft)]",
  unavailable: "border-[var(--pending)] bg-[var(--pending-surface)]",
  error: "border-[var(--error)] bg-[var(--error-surface)]",
};

function copy(kind: PlaceDetailsFailureKind, messages: PlaceMessages) {
  if (kind === "notFound")
    return { title: messages.notFoundTitle, body: messages.notFoundCopy };
  if (kind === "unavailable")
    return { title: messages.unavailableTitle, body: messages.unavailableCopy };
  return { title: messages.detailsErrorTitle, body: messages.detailsErrorCopy };
}

/**
 * A place that cannot be shown. Not Found leads back to Discover, the other
 * two offer to try again. The heading takes focus and names the browser tab.
 */
export function PlaceStateScreen({
  kind,
  messages,
  backTo,
  backState,
  retrying,
  onRetry,
}: PlaceStateScreenProps) {
  const headingRef = useRef<HTMLHeadingElement>(null);
  const { title, body } = copy(kind, messages);

  useEffect(() => {
    headingRef.current?.focus();
  }, [kind]);
  useEffect(() => {
    document.title = `${title} · TripMind`;
  }, [title]);

  return (
    <div className="mx-auto w-full max-w-[44rem] flex-1 space-y-4 self-start">
      {kind === "notFound" ? null : (
        <BackToResults to={backTo} state={backState} messages={messages} />
      )}
      <h1
        ref={headingRef}
        tabIndex={-1}
        className="text-[length:var(--font-title)] leading-tight font-bold tracking-tight break-words"
      >
        {title}
      </h1>
      <div
        className={`space-y-3 rounded-[var(--radius-surface)] border-s-4 p-4 text-[var(--text)] ${toneClasses[kind]}`}
      >
        <p>{body}</p>
        {kind === "notFound" ? (
          <Link
            to="/places"
            className="inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] border border-[var(--action)] bg-[var(--action)] px-3.5 font-semibold text-[var(--on-action)] no-underline hover:brightness-90"
          >
            {messages.backToDiscover}
          </Link>
        ) : (
          <Button onClick={onRetry} aria-busy={retrying} disabled={retrying}>
            {messages.retry}
          </Button>
        )}
      </div>
    </div>
  );
}
