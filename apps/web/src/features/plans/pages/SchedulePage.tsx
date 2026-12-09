import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router";
import { formatDateTime, useLocale } from "@/shared/i18n";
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

export type SchedulePageProps = PlanAccessProps;

const SAVED_PATH = "/plans?tab=saved";

/** A saved schedule, read-only: warnings, the route timeline and spending. */
export function SchedulePage(props: SchedulePageProps) {
  const { client, account } = props;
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
  // The confirmation after a Save arrives in router state and is shown once:
  // the state is cleared, so a reload or a later visit shows none.
  const location = useLocation();
  const navigate = useNavigate();
  const [notice] = useState(() => readSaveNotice(location.state));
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
        to={SAVED_PATH}
        className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
      >
        {copy.scheduleBackToSaved}
      </Link>
      <h1 ref={heading} tabIndex={-1} className="text-3xl font-bold">
        {trip?.dates ?? copy.scheduleTitle}
      </h1>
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
        {schedule && trip && (
          <>
            <div className="space-y-1">
              <p className="font-semibold">{trip.scope}</p>
              <p className="text-sm text-[var(--muted)]">
                {copy.savedAtBy
                  .replace("{when}", formatDateTime(schedule.savedAt, locale))
                  .replace("{name}", schedule.creatorDisplayName)}
              </p>
              <p className="text-sm text-[var(--muted)]">
                {copy.scheduleReadOnly}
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
              <ScheduleItinerary schedule={schedule} />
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
