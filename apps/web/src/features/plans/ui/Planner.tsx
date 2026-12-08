import { useCallback, useEffect, useId, useRef } from "react";
import { Link } from "react-router";
import type { HttpClient } from "@/shared/api";
import { formatVnd, useLocale, type SupportedLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, LiveAnnouncer, Panel } from "@/shared/ui";
import type { PlanningSession } from "../api/planningSchemas";
import {
  changePlanningInputs,
  replacePlanningDraft,
  startingPlaceName,
} from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  setStopTimes,
  toDraftRequest,
  toEditableItinerary,
  type EditableDay,
  type EditResult,
} from "../model/draftEdits";
import { stopFocusKey } from "../model/focusKeys";
import { formatLocalDate } from "../model/formatLocalDate";
import type { PlanningProblem } from "../model/planningProblem";
import type { TripChanges } from "../model/tripForm";
import { useDraftWrites, type WriteOutcome } from "../model/useDraftWrites";
import { DayCard } from "./DayCard";
import { ParticipantsCard } from "./ParticipantsCard";
import type { TimeCommit } from "./StopCard";
import { TripDetailsDialog } from "./TripDetailsDialog";

const linkClass =
  "inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4";

function savedTime(iso: string, locale: SupportedLocale): string {
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    hour: "2-digit",
    minute: "2-digit",
    timeZone: "Asia/Ho_Chi_Minh",
  }).format(new Date(iso));
}

/** Trip dates and itinerary dates, in order, with each date's window. */
function plannerDays(session: PlanningSession) {
  const stopsByDate = new Map(
    session.draft.itinerary.map((day) => [day.date, day.stops]),
  );
  const dates = new Set([
    ...session.inputs.days.map((day) => day.date),
    ...stopsByDate.keys(),
  ]);
  let number = 1;
  return [...dates].sort().map((date) => {
    const stops = stopsByDate.get(date) ?? [];
    const firstNumber = number;
    number += stops.length;
    return {
      date,
      window: session.inputs.days.find((day) => day.date === date) ?? null,
      stops,
      firstNumber,
    };
  });
}

interface Props {
  session: PlanningSession;
  client: HttpClient;
  onStored: (session: PlanningSession) => void;
  onClosed: (state: "saved" | "cancelled", scheduleId: string | null) => void;
  onSessionProblem: (problem: PlanningProblem) => void;
  /** Reads the latest session; true when it is shown. */
  onReload: () => Promise<boolean>;
  beforeSend: () => void;
  isCurrent: () => boolean;
}

export function Planner({
  session,
  client,
  onStored,
  onClosed,
  onSessionProblem,
  onReload,
  beforeSend,
  isCurrent,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const container = useRef<HTMLDivElement>(null);
  const handledFocus = useRef(0);
  const summaryHeading = useId();
  const writes = useDraftWrites({
    session,
    onStored,
    onClosed,
    onSessionProblem,
    isCurrent,
    beforeSend,
  });
  const open = session.state === "open";
  const stale = writes.notice?.kind === "stale";
  const disabled = !open || writes.busy || stale;
  // Typed times survive only while a failure offers Try again; a stored or
  // rejected write returns every field to the stored draft.
  const syncToken = `${session.draft.draftRevision}:${writes.rejections}`;

  const focusKey = useCallback((key: string) => {
    container.current
      ?.querySelector<HTMLElement>(`[data-focus-key="${key}"]`)
      ?.focus();
  }, []);

  // Focus returns to the edited control once the controls are enabled.
  useEffect(() => {
    const request = writes.focusRequest;
    if (!request || writes.busy || handledFocus.current === request.id) return;
    handledFocus.current = request.id;
    focusKey(request.key);
  }, [writes.focusRequest, writes.busy, focusKey]);

  useEffect(() => {
    if (writes.notice?.kind === "stale") focusKey("load-latest");
    if (writes.notice?.kind === "failed") focusKey("retry");
  }, [writes.notice, focusKey]);

  /** Applies one edit to the latest draft and stores the whole draft. */
  const editDraft = (
    edit: (itinerary: EditableDay[]) => EditResult,
    focus: string,
    message: string,
  ): boolean => {
    if (writes.isBusy()) return false;
    if (!edit(toEditableItinerary(session.draft)).ok) return false;
    void writes.submit({
      send: (current) => {
        const result = edit(toEditableItinerary(current.draft));
        if (!result.ok) return Promise.reject(new RangeError(result.reason));
        return replacePlanningDraft(
          client,
          current.sessionId,
          toDraftRequest(current.draft.draftRevision, result.itinerary),
          locale,
        );
      },
      focusKey: focus,
      message,
    });
    return true;
  };

  const commitTimes: TimeCommit = (position, times, control) => {
    if (writes.isBusy()) return "ignored";
    const stop = session.draft.itinerary.find(
      (day) => day.date === position.date,
    )?.stops[position.index];
    const message = copy.stopTimeChanged.replace(
      "{place}",
      stop ? startingPlaceName(stop.place, locale) : "",
    );
    const stored = editDraft(
      (itinerary) =>
        setStopTimes(itinerary, position, times.startMinute, times.durationMin),
      stopFocusKey(position, control),
      message,
    );
    return stored ? "accepted" : "refused";
  };

  /** Sends changed trip details; the dialog shows field errors itself. */
  const changeTrip = (changes: TripChanges): Promise<WriteOutcome> => {
    if (writes.isBusy()) return Promise.resolve({ kind: "skipped" });
    return writes.submit({
      send: (current) =>
        changePlanningInputs(
          client,
          current.sessionId,
          { inputRevision: current.inputRevision, ...changes },
          locale,
        ),
      focusKey: "edit-trip",
      message: copy.tripUpdated,
      inline: true,
    });
  };

  /** Replaces a group trip's participants; the card shows errors itself. */
  const changeParticipants = (
    participantIds: string[],
  ): Promise<WriteOutcome> => {
    if (writes.isBusy()) return Promise.resolve({ kind: "skipped" });
    return writes.submit({
      send: (current) =>
        changePlanningInputs(
          client,
          current.sessionId,
          { inputRevision: current.inputRevision, participantIds },
          locale,
        ),
      focusKey: "participants",
      message: copy.participantsUpdated,
      inline: true,
    });
  };

  const loadLatest = async () => {
    if (await onReload()) writes.resume();
  };

  const { inputs } = session;
  const budget =
    inputs.scope === "group"
      ? copy.budgetGroupLive.replace(
          "{amount}",
          session.evaluation
            ? formatVnd(session.evaluation.budget.amountVnd, locale)
            : "—",
        )
      : copy.budgetIndividual.replace(
          "{amount}",
          inputs.individualBudgetVnd === null
            ? "—"
            : formatVnd(inputs.individualBudgetVnd, locale),
        );
  const firstDate = inputs.days[0]!.date;
  const lastDate = inputs.days.at(-1)!.date;
  const status = writes.busy
    ? copy.draftStatusSaving
    : writes.notice?.kind === "failed"
      ? copy.draftStatusError
      : copy.draftStatusSaved.replace(
          "{time}",
          savedTime(session.updatedAt, locale),
        );

  return (
    <div ref={container} className="space-y-6">
      {stale && (
        <div
          role="alert"
          className="space-y-2 rounded-[var(--radius-control)] border-s-4 border-[var(--error)] bg-[var(--error-surface)] p-4"
        >
          <h2 className="text-lg font-bold text-[var(--error)]">
            {copy.staleTitle}
          </h2>
          <p>{copy.staleBody}</p>
          <Button
            variant="primary"
            data-focus-key="load-latest"
            onClick={() => void loadLatest()}
          >
            {copy.loadLatest}
          </Button>
        </div>
      )}
      {writes.notice?.kind === "failed" && (
        <FeedbackBanner
          tone="error"
          message={
            writes.notice.unavailable ? copy.writeUnavailable : copy.writeError
          }
          action={
            <Button
              data-focus-key="retry"
              disabled={writes.busy}
              onClick={writes.retry}
            >
              {copy.tryAgain}
            </Button>
          }
        />
      )}
      {writes.notice?.kind === "rejected" && (
        <FeedbackBanner tone="error" message={copy.writeRejected} />
      )}
      {!open && (
        <Panel role="status" className="space-y-2">
          <h2 className="text-lg font-bold">{copy.closedTitle}</h2>
          <p>
            {session.state === "saved"
              ? copy.closedSaved
              : copy.closedCancelled}
          </p>
          {session.state === "saved" && session.scheduleId && (
            <Link
              to={`/schedules/${encodeURIComponent(session.scheduleId)}`}
              className={linkClass}
            >
              {copy.viewSchedule}
            </Link>
          )}
        </Panel>
      )}
      <section aria-labelledby={summaryHeading}>
        <Panel className="space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 id={summaryHeading} className="text-xl font-bold">
              {copy.tripDetails}
            </h2>
            {open && (
              <TripDetailsDialog
                session={session}
                client={client}
                disabled={disabled}
                onSubmit={changeTrip}
              />
            )}
          </div>
          <p className="font-semibold">
            {inputs.group
              ? copy.groupScope.replace("{name}", inputs.group.name)
              : copy.individual}
          </p>
          <p>
            {copy.dates
              .replace("{start}", formatLocalDate(firstDate, locale))
              .replace("{end}", formatLocalDate(lastDate, locale))}
          </p>
          <p>
            {copy.from.replace(
              "{place}",
              startingPlaceName(inputs.startingPlace, locale),
            )}
          </p>
          <p>{budget}</p>
          {open && <p className="text-sm text-[var(--muted)]">{status}</p>}
          {open && session.participantChoices && (
            <ParticipantsCard
              session={session}
              choices={session.participantChoices}
              disabled={disabled}
              onSubmit={changeParticipants}
            />
          )}
        </Panel>
      </section>
      <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-5">
        <div
          data-testid="planner-itinerary"
          className="min-w-0 space-y-4 lg:col-span-3"
          inert={stale}
        >
          {plannerDays(session).map((day) => (
            <DayCard
              key={day.date}
              {...day}
              disabled={disabled}
              syncToken={syncToken}
              onCommitTimes={commitTimes}
            />
          ))}
        </div>
        {/* FEAT-004-T09 fills this region with the spending and checks panel. */}
        <div data-testid="planner-review" className="min-w-0 lg:col-span-2" />
      </div>
      <LiveAnnouncer
        announcement={writes.announcement}
        testId="planner-announcer"
      />
    </div>
  );
}
