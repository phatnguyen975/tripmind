import { useId, type ReactNode, type RefObject } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, Panel } from "@/shared/ui";
import { formatDateTime } from "./formatDateTime";
import { groupMessages } from "./messages";

export interface InvitationStatus {
  live: boolean;
  expiresAt: string | null;
}

export type InvitationCardState =
  | { status: "pending" }
  | { status: "error"; retry: () => void }
  | { status: "ready"; data: InvitationStatus };

export function InvitationLinkCard({
  state,
  actions,
  headingRef,
}: {
  state: InvitationCardState;
  /** Lets the page move focus here when a control disappears. */
  headingRef?: RefObject<HTMLHeadingElement | null>;
  /** Controls shown once the status is known. */
  actions?: ReactNode;
}) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const headingId = useId();
  return (
    <Panel role="region" aria-labelledby={headingId}>
      <h2
        id={headingId}
        ref={headingRef}
        tabIndex={-1}
        className="text-xl font-bold"
      >
        {copy.inviteTitle}
      </h2>
      {state.status === "pending" && (
        <p role="status" className="mt-4">
          {copy.inviteLoading}
        </p>
      )}
      {state.status === "error" && (
        <div className="mt-4 space-y-3">
          <p>{copy.inviteError}</p>
          <Button onClick={state.retry}>{copy.retry}</Button>
        </div>
      )}
      {state.status === "ready" && (
        <p className="mt-4 break-words">
          {state.data.live && state.data.expiresAt !== null
            ? copy.inviteLive.replace(
                "{date}",
                formatDateTime(state.data.expiresAt, locale),
              )
            : copy.inviteNone}
        </p>
      )}
      <p className="mt-2 text-sm text-[var(--muted)]">{copy.inviteHint}</p>
      {state.status === "ready" && actions && (
        <div className="mt-4 flex flex-wrap gap-2">{actions}</div>
      )}
    </Panel>
  );
}
