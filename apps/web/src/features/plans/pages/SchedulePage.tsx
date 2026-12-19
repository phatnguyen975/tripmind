import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router";
import { formatDateTime, useLocale } from "@/shared/i18n";
import { startingPlaceName } from "../api/plansApi";
import { getSchedule, schedulesQueryKeys } from "../api/schedulesApi";
import { plansMessages } from "../locales/messages";
import {
  planAccess,
  usePlanRequestOutcome,
  type PlanAccessProps,
} from "../model/planAccess";
import { readSaveNotice } from "../model/saveNotice";
import { describeTrip } from "../model/tripLabels";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { ScheduleItinerary } from "../ui/ScheduleItinerary";
import { ScheduleSpending } from "../ui/ScheduleSpending";
import { ScheduleStatus } from "../ui/ScheduleStatus";
import { SaveNoticeStatus } from "../ui/SaveNoticeStatus";
import { usePageHeading } from "../ui/usePageHeading";

interface ShownSchedule {
  scheduleId: string;
  /** The current accepted revision. */
  revision: number;
}

// The slots take primitives only, so that the feature that fills them needs
// no plans type.
export type SchedulePageProps = PlanAccessProps & {
  renderStopExtra?: (stop: ShownSchedule & { stopId: string }) => ReactNode;
  renderBelowItinerary?: (
    schedule: ShownSchedule & {
      stops: { stopId: string; placeName: string }[];
    },
  ) => ReactNode;
};

const SAVED_PATH = "/plans?tab=saved";

function readReturnTo(state: unknown): string {
  if (
    state &&
    typeof state === "object" &&
    "returnTo" in state &&
    typeof state.returnTo === "string" &&
    state.returnTo.startsWith("/plans")
  ) {
    return state.returnTo;
  }
  return SAVED_PATH;
}

/** A saved schedule, read-only: warnings, the route timeline and spending. */
export function SchedulePage(props: SchedulePageProps) {
  const { client, account, renderStopExtra, renderBelowItinerary } = props;
  const { scheduleId = "" } = useParams();
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const warningsId = useId();
  const access = planAccess(props);
  const accountId = account?.id ?? "";
  const query = useQuery({
    queryKey: schedulesQueryKeys.one(accountId, locale, scheduleId),
    queryFn: ({ signal }) =>
      getSchedule(client, scheduleId, { locale, signal }),
    enabled: access === "eligible",
    // A language switch reads the schedule again, in the new language,
    // without blanking the page or moving focus.
    placeholderData: keepPreviousData,
    retry: false,
    gcTime: 0,
  });
  const kind = usePlanRequestOutcome(query.error, props);
  const schedule = query.data;
  const load =
    kind === "accessDenied"
      ? "denied"
      : schedule
        ? "ready"
        : kind === "scheduleNotFound"
          ? "notFound"
          : query.isError
            ? "error"
            : "pending";

  const trip = schedule
    ? describeTrip(
        {
          scope: schedule.scope,
          group: schedule.group,
          startDate: schedule.days[0]?.date ?? "",
          endDate: schedule.days.at(-1)?.date ?? "",
        },
        locale,
      )
    : null;
  const shown = schedule
    ? {
        scheduleId: schedule.scheduleId,
        revision: schedule.revision ?? schedule.sharedEdit?.revision ?? 1,
      }
    : null;
  // The confirmation after a Save arrives in router state and is shown once:
  // the state is cleared, so a reload or a later visit shows none.
  const location = useLocation();
  const navigate = useNavigate();
  const [returnTo] = useState(() => readReturnTo(location.state));
  const [notice] = useState(() => readSaveNotice(location.state));
  const [sharedEditUpdated] = useState(() =>
    Boolean(
      location.state &&
      typeof location.state === "object" &&
      "sharedEditUpdated" in location.state &&
      location.state.sharedEditUpdated,
    ),
  );
  const cleared = useRef(false);
  useEffect(() => {
    if (!notice || cleared.current) return;
    cleared.current = true;
    navigate(`${location.pathname}${location.search}`, {
      replace: true,
      state: null,
    });
  }, [notice, navigate, location.pathname, location.search]);
  const heading = usePageHeading(
    trip
      ? copy.scheduleDocumentTitle.replace("{dates}", trip.dates)
      : copy.scheduleTitle,
  );

  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <Link
        to={returnTo}
        className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
      >
        {copy.scheduleBackToSaved}
      </Link>
      <div className="flex flex-wrap items-center justify-between gap-4">
        <h1 ref={heading} tabIndex={-1} className="text-3xl font-bold">
          {trip?.dates ?? copy.scheduleTitle}
        </h1>
        {sharedEditUpdated && (
          <p
            role="status"
            className="rounded-[var(--radius-control)] border border-[var(--line)]/40 bg-[var(--soft)] px-3 py-2 text-sm font-semibold"
          >
            {copy.sharedEditUpdatedNotice}
          </p>
        )}
        {schedule?.sharedEdit?.state === "editable" && (
          <Link
            to={`/schedules/${encodeURIComponent(schedule.scheduleId)}/edit`}
            state={{ returnTo }}
            className="inline-flex min-h-11 items-center justify-center rounded-[var(--radius-control)] border border-[var(--action)] bg-[var(--action)] px-4 py-2 text-sm font-semibold text-[var(--on-action)] no-underline hover:brightness-90"
          >
            {copy.scheduleEditAction}
          </Link>
        )}
      </div>
      {notice && <SaveNoticeStatus groupName={notice.groupName} />}
      <PlanAccessGate
        access={access}
        load={load}
        onRetry={() => void query.refetch()}
        notFound={{
          title: copy.scheduleNotFoundTitle,
          body: copy.scheduleNotFoundBody,
          to: SAVED_PATH,
          label: copy.scheduleBackToSaved,
        }}
      >
        {schedule && trip && shown && (
          <>
            <div className="space-y-1">
              <p className="font-semibold">{trip.scope}</p>
              <p className="text-sm text-[var(--muted)]">
                {copy.savedAtBy
                  .replace("{when}", formatDateTime(schedule.savedAt, locale))
                  .replace("{name}", schedule.creatorDisplayName)}
              </p>
              <p className="text-sm text-[var(--muted)]">
                {schedule.scope === "individual"
                  ? copy.scheduleReadOnlyIndividual
                  : schedule.sharedEdit?.state === "tripDatePast"
                    ? copy.scheduleReadOnlyPast
                    : copy.scheduleReadOnly}
              </p>
            </div>
            {schedule.warnings.length > 0 && (
              <section
                aria-labelledby={warningsId}
                className="space-y-3 rounded-[var(--radius-surface)] border border-[var(--pending)] bg-[var(--pending-surface)] p-5"
              >
                <h2 id={warningsId} className="text-xl font-bold">
                  {copy.scheduleWarnings}
                </h2>
                <ul className="list-disc space-y-1 ps-5">
                  {schedule.warnings.map((warning, index) => (
                    <li key={index}>{warning.message}</li>
                  ))}
                </ul>
              </section>
            )}
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[3fr_2fr] lg:items-start">
              <div className="min-w-0 space-y-4">
                <ScheduleItinerary
                  schedule={schedule}
                  renderStopExtra={
                    renderStopExtra &&
                    ((stopId) => renderStopExtra({ ...shown, stopId }))
                  }
                />
                {renderBelowItinerary?.({
                  ...shown,
                  stops: schedule.itinerary.flatMap((day) =>
                    day.stops.map((stop) => ({
                      stopId: stop.stopId,
                      placeName: startingPlaceName(stop.place, locale),
                    })),
                  ),
                })}
              </div>
              <div className="space-y-4">
                {schedule.budgetStatus && (
                  <ScheduleStatus
                    status={schedule.budgetStatus}
                    participants={schedule.participants}
                  />
                )}
                <ScheduleSpending
                  schedule={schedule}
                  status={schedule.budgetStatus}
                />
              </div>
            </div>
          </>
        )}
      </PlanAccessGate>
    </section>
  );
}
