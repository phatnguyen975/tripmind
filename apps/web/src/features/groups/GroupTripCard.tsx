import { useId } from "react";
import { Link } from "react-router";
import { formatVnd, useLocale } from "@/shared/i18n";
import { Button, Panel, StatusChip } from "@/shared/ui";
import { groupMessages } from "./messages";
import type { GroupLimits } from "./SpendingLimits";

export interface TripParticipants {
  eligibleParticipants: {
    memberId: string;
    displayName: string;
    isOrganizer: boolean;
  }[];
  unavailableMembers: { memberId: string; displayName: string }[];
  limits: GroupLimits;
}

export type TripCardState =
  | { status: "pending" }
  | { status: "error"; retry: () => void }
  | { status: "ready"; data: TripParticipants };

const linkClass =
  "inline-flex min-h-[44px] items-center rounded-[var(--radius-control)] border px-3.5 py-2 font-semibold no-underline";

export function GroupTripCard({
  groupId,
  state,
}: {
  groupId: string;
  state: TripCardState;
}) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const headingId = useId();
  const unavailableId = useId();
  return (
    <Panel role="region" aria-labelledby={headingId}>
      <h2 id={headingId} className="text-xl font-bold">
        {copy.tripTitle}
      </h2>
      {state.status === "pending" && (
        <p role="status" className="mt-4">
          {copy.tripLoading}
        </p>
      )}
      {state.status === "error" && (
        <div className="mt-4 space-y-3">
          <p>{copy.tripError}</p>
          <Button onClick={state.retry}>{copy.retry}</Button>
        </div>
      )}
      {state.status === "ready" && (
        <>
          <p className="mt-2 text-sm text-[var(--muted)]">{copy.tripIntro}</p>
          <ul className="mt-4 space-y-3">
            {state.data.eligibleParticipants.map((member) => (
              <li
                key={member.memberId}
                className="flex flex-wrap items-center gap-2 break-words"
              >
                <span aria-hidden="true">✓</span>
                <span className="min-w-0 break-words">
                  {member.displayName}
                </span>
                <span className="text-sm text-[var(--muted)]">
                  {copy.selectedByDefault}
                </span>
                {member.isOrganizer && <StatusChip label={copy.organizer} />}
              </li>
            ))}
          </ul>
          {state.data.unavailableMembers.length === 0 ? (
            <p className="mt-4">{copy.noneUnavailable}</p>
          ) : (
            <>
              <h3 id={unavailableId} className="mt-4 font-bold">
                {copy.unavailableTitle}
              </h3>
              <ul aria-labelledby={unavailableId} className="mt-2 space-y-3">
                {state.data.unavailableMembers.map((member) => (
                  <li
                    key={member.memberId}
                    className="flex flex-wrap items-center gap-2 break-words"
                  >
                    <span className="min-w-0 break-words">
                      {member.displayName}
                    </span>
                    <StatusChip label={copy.unavailableChip} tone="pending" />
                  </li>
                ))}
              </ul>
            </>
          )}
          <p className="mt-4 text-sm">
            {copy.tripLimits
              .replace(
                "{budget}",
                state.data.limits.groupBudgetVnd === null
                  ? copy.tripNoBudget
                  : formatVnd(state.data.limits.groupBudgetVnd, locale),
              )
              .replace(
                "{cap}",
                state.data.limits.effectiveCapVnd === null
                  ? copy.tripNoCap
                  : formatVnd(state.data.limits.effectiveCapVnd, locale),
              )}
          </p>
        </>
      )}
      {/* Planning routes are built here: the groups feature cannot import plans. */}
      <div className="mt-4 flex flex-wrap gap-2">
        <Link
          to={`/plans/new?group=${encodeURIComponent(groupId)}`}
          className={`${linkClass} border-[var(--action)] bg-[var(--action)] text-[var(--on-action)] hover:brightness-90`}
        >
          {copy.planGroupTrip}
        </Link>
        <Link
          to={`/plans?tab=saved&group=${encodeURIComponent(groupId)}`}
          className={`${linkClass} border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]`}
        >
          {copy.groupSchedules}
        </Link>
      </div>
    </Panel>
  );
}
