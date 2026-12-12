import { useQueryClient } from "@tanstack/react-query";
import { useCallback, useEffect, useId, useRef, useState } from "react";
import { Link } from "react-router";
import type { HttpClient } from "@/shared/api";
import { formatVnd, useLocale, type SupportedLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  LiveAnnouncer,
  Panel,
  type Announcement,
} from "@/shared/ui";
import type {
  PlanningEvaluation,
  PlanningSession,
} from "../api/planningSchemas";
import type { Schedule } from "../api/scheduleSchemas";
import {
  changePlanningInputs,
  getPlannedPlace,
  plansQueryKeys,
  replacePlanningDraft,
  startingPlaceName,
  type PickerPlace,
} from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  addStop,
  MAX_STOPS_PER_DATE,
  moveStopToDate,
  moveStopWithinDate,
  removeStop,
  reorderStop,
  replaceStopPlace,
  setOption,
  setQuantity,
  setStopTimes,
  toDraftRequest,
  toEditableItinerary,
  type EditableDay,
  type EditResult,
  type StopPosition,
} from "../model/draftEdits";
import { addStopFocusKey, stopFocusKey } from "../model/focusKeys";
import { reviewEvaluation } from "../model/evaluationReview";
import { formatLocalDate } from "../model/formatLocalDate";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "../model/planningProblem";
import type { TripChanges } from "../model/tripForm";
import { useDraftWrites, type WriteOutcome } from "../model/useDraftWrites";
import { useScheduleSave } from "../model/useScheduleSave";
import { AgentPanel } from "./AgentPanel";
import { DayCard } from "./DayCard";
import { ParticipantsCard } from "./ParticipantsCard";
import { PlacePicker, type PickNotice } from "./PlacePicker";
import { ReviewPanel, type RecheckResult } from "./ReviewPanel";
import { SaveScheduleDialog } from "./SaveScheduleDialog";
import { SummaryBar } from "./SummaryBar";
import type { StopActions, TimeCommit } from "./StopCard";
import type { OptionChange, OptionsTrip, QuantityCommit } from "./StopOptions";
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

/** What the place picker was opened for. */
type PickerTarget =
  { kind: "add"; date: string } | { kind: "replace"; position: StopPosition };

interface Props {
  session: PlanningSession;
  client: HttpClient;
  /** Whether Agent Mode sessions get their Agent panel. */
  agentMode: boolean;
  onStored: (session: PlanningSession) => void;
  onClosed: (state: "saved" | "cancelled", scheduleId: string | null) => void;
  onSessionProblem: (problem: PlanningProblem) => void;
  /** Reads the latest session; true when it is shown. */
  onReload: () => Promise<boolean>;
  /** Reads the session again; the session shown, or null when it failed. */
  onRecheck: () => Promise<PlanningSession | null>;
  /** Makes the `Idempotency-Key` of one review dialog or Start. */
  createKey: () => string;
  /** Keys this account's run reads. */
  accountId: string;
  /** A Start admitted a run; the session now resumes it. */
  onRunStarted: (runId: string) => void;
  /** A Save was accepted; the page opens the schedule. */
  onSaved: (schedule: Schedule, groupName: string | null) => void;
  /** The evaluation of a rejected Save replaces the shown one. */
  onEvaluation: (evaluation: PlanningEvaluation) => void;
  beforeSend: () => void;
  isCurrent: () => boolean;
}

export function Planner({
  session,
  client,
  agentMode,
  onStored,
  onClosed,
  onSessionProblem,
  onReload,
  onRecheck,
  createKey,
  accountId,
  onRunStarted,
  onSaved,
  onEvaluation,
  beforeSend,
  isCurrent,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const container = useRef<HTMLDivElement>(null);
  const handledFocus = useRef(0);
  const summaryHeading = useId();
  const queryClient = useQueryClient();
  const [picker, setPicker] = useState<PickerTarget | null>(null);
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

  // Focus returns to the edited control once the controls are enabled and,
  // after a stored write, once its response session is shown.
  const shownInput = session.inputRevision;
  const shownDraft = session.draft.draftRevision;
  useEffect(() => {
    const request = writes.focusRequest;
    if (!request || writes.busy || handledFocus.current === request.id) return;
    const { revisions } = request;
    if (
      revisions &&
      (shownInput < revisions.input || shownDraft < revisions.draft)
    ) {
      return;
    }
    handledFocus.current = request.id;
    focusKey(request.key);
  }, [writes.focusRequest, writes.busy, shownInput, shownDraft, focusKey]);

  useEffect(() => {
    if (writes.notice?.kind === "stale") focusKey("load-latest");
    if (writes.notice?.kind === "failed") focusKey("retry");
  }, [writes.notice, focusKey]);

  /** Applies one edit to the latest draft and stores the whole draft. */
  const editDraft = (
    edit: (itinerary: EditableDay[]) => EditResult,
    focus: string,
    message: string,
    rejectedFocus?: string,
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
          toDraftRequest(
            current.draft.draftRevision,
            result.itinerary,
            current.mode,
          ),
          locale,
        );
      },
      focusKey: focus,
      rejectedFocusKey: rejectedFocus,
      message,
    });
    return true;
  };

  const stopsOn = (date: string) =>
    session.draft.itinerary.find((day) => day.date === date)?.stops ?? [];

  const stopName = (position: StopPosition) => {
    const stop = stopsOn(position.date)[position.index];
    return stop ? startingPlaceName(stop.place, locale) : "";
  };

  const commitTimes: TimeCommit = (position, times, control) => {
    if (writes.isBusy()) return "ignored";
    const message = copy.stopTimeChanged.replace("{place}", stopName(position));
    const stored = editDraft(
      (itinerary) =>
        setStopTimes(itinerary, position, times.startMinute, times.durationMin),
      stopFocusKey(position, control),
      message,
    );
    return stored ? "accepted" : "refused";
  };

  const openPicker = (target: PickerTarget) => {
    if (!writes.isBusy()) setPicker(target);
  };

  /** Adds a stop for the chosen place, after reading its typical duration. */
  const addPlace = async (
    date: string,
    place: PickerPlace,
  ): Promise<PickNotice | null> => {
    const window = session.inputs.days.find((day) => day.date === date);
    if (!window) return "writeRejected";
    let durationMin: number;
    try {
      const details = await queryClient.fetchQuery({
        queryKey: plansQueryKeys.place(place.id),
        queryFn: ({ signal }) => getPlannedPlace(client, place.id, signal),
      });
      durationMin = details.typicalDurationMin;
    } catch (error) {
      const problem = describePlanningProblem(error);
      if (problem.kind === "placeNotFound") return "placeGone";
      return problem.kind === "unavailable" ? "writeUnavailable" : "writeError";
    }
    const edit = (itinerary: EditableDay[]) =>
      addStop(itinerary, window, { placeId: place.id, durationMin });
    const check = edit(toEditableItinerary(session.draft));
    if (!check.ok) {
      return check.reason === "dateFull" ? "dateFull" : "writeRejected";
    }
    // Add a stop is disabled once the date is full, so focus then goes to
    // the new stop.
    const index = stopsOn(date).length;
    const focus =
      index + 1 >= MAX_STOPS_PER_DATE
        ? stopFocusKey({ date, index }, "replace")
        : addStopFocusKey(date);
    const message = copy.stopAdded.replace(
      "{place}",
      startingPlaceName(place, locale),
    );
    const stored = editDraft(edit, focus, message, addStopFocusKey(date));
    return stored ? null : "writeError";
  };

  const pickPlace = (place: PickerPlace): Promise<PickNotice | null> => {
    if (!picker) return Promise.resolve(null);
    if (picker.kind === "add") return addPlace(picker.date, place);
    // The server gives the stop a new identity and clears its selections.
    const { position } = picker;
    const stored = editDraft(
      (itinerary) => ({
        ok: true,
        itinerary: replaceStopPlace(itinerary, position, place.id),
      }),
      stopFocusKey(position, "replace"),
      copy.stopReplaced.replace("{place}", startingPlaceName(place, locale)),
    );
    return Promise.resolve(stored ? null : "writeError");
  };

  /**
   * Removes a stop. Focus goes to the next stop's Remove, then the previous
   * stop's, then the date's Add a stop. A date no longer in the trip has no
   * Add a stop and disappears once empty, so focus then goes to Edit details.
   * After a rejection, focus stays on the stop's own Remove.
   */
  const removeAt = (position: StopPosition) => {
    const remaining = stopsOn(position.date).length - 1;
    const inTrip = session.inputs.days.some(
      (day) => day.date === position.date,
    );
    const focus =
      position.index < remaining
        ? stopFocusKey(position, "remove")
        : position.index > 0
          ? stopFocusKey({ ...position, index: position.index - 1 }, "remove")
          : inTrip
            ? addStopFocusKey(position.date)
            : "edit-trip";
    editDraft(
      (itinerary) => ({ ok: true, itinerary: removeStop(itinerary, position) }),
      focus,
      copy.stopRemoved.replace("{place}", stopName(position)),
      stopFocusKey(position, "remove"),
    );
  };

  /**
   * Swaps a stop with its neighbour. Focus stays on the moved stop's control
   * in the same direction, or the opposite one at the edge; after a
   * rejection it stays where it was.
   */
  const move = (position: StopPosition, offset: -1 | 1) => {
    const count = stopsOn(position.date).length;
    const index = position.index + offset;
    const atEdge = offset < 0 ? index === 0 : index === count - 1;
    const direction = offset < 0 ? "up" : "down";
    const opposite = offset < 0 ? "down" : "up";
    editDraft(
      (itinerary) => ({
        ok: true,
        itinerary: moveStopWithinDate(itinerary, position, offset),
      }),
      stopFocusKey(
        { date: position.date, index },
        atEdge ? opposite : direction,
      ),
      copy.stopMoved.replace("{place}", stopName(position)),
      stopFocusKey(position, direction),
    );
  };

  /** Moves a dragged stop; focus goes to its Change place. */
  const reorder = (position: StopPosition, toIndex: number) => {
    editDraft(
      (itinerary) => ({
        ok: true,
        itinerary: reorderStop(itinerary, position, toIndex),
      }),
      stopFocusKey({ date: position.date, index: toIndex }, "replace"),
      copy.stopMoved.replace("{place}", stopName(position)),
      stopFocusKey(position, "replace"),
    );
  };

  /**
   * Appends a stop to another trip date. Focus follows it to its Move to
   * day, or to Change place when a one-day trip leaves no other date.
   */
  const moveToDay = (position: StopPosition, date: string) => {
    const index = stopsOn(date).length;
    editDraft(
      (itinerary) => moveStopToDate(itinerary, position, date),
      stopFocusKey(
        { date, index },
        session.inputs.days.length > 1 ? "moveDay" : "replace",
      ),
      copy.stopMoved.replace("{place}", stopName(position)),
      stopFocusKey(position, "moveDay"),
    );
  };

  /** Selects or clears one option for the given participants at a stop. */
  const changeOption: OptionChange = (position, change) => {
    editDraft(
      (itinerary) => ({
        ok: true,
        itinerary: setOption(
          itinerary,
          position,
          change.participantIds,
          change.optionId,
          change.selected,
        ),
      }),
      change.focusKey,
      copy.optionsChanged.replace("{place}", stopName(position)),
      change.rejectedFocusKey,
    );
  };

  const changeQuantity: QuantityCommit = (position, change) => {
    if (writes.isBusy()) return "ignored";
    const stored = editDraft(
      (itinerary) => ({
        ok: true,
        itinerary: setQuantity(
          itinerary,
          position,
          change.participantId,
          change.optionId,
          change.quantity,
        ),
      }),
      change.focusKey,
      copy.optionsChanged.replace("{place}", stopName(position)),
    );
    return stored ? "accepted" : "refused";
  };

  const stopActions: StopActions = {
    commitTimes,
    move,
    reorder,
    moveToDay,
    replace: (position) => openPicker({ kind: "replace", position }),
    remove: removeAt,
    setOption: changeOption,
    setQuantity: changeQuantity,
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

  const review = reviewEvaluation({
    evaluationStatus: session.evaluationStatus,
    evaluation: session.evaluation,
    draft: session.draft,
  });

  const stopTitle = (stopId: string) => {
    for (const day of session.draft.itinerary) {
      const found = day.stops.find((stop) => stop.stopId === stopId);
      if (found) return startingPlaceName(found.place, locale);
    }
    return "";
  };

  const goToStop = (stopId: string) =>
    container.current
      ?.querySelector<HTMLElement>(`[data-stop-id="${stopId}"]`)
      ?.focus();

  /** Check again reads the session; it is a read, so it skips the writes. */
  const recheck = async (): Promise<RecheckResult> => {
    if (writes.isBusy() || stale) return { kind: "skipped" };
    const next = await onRecheck();
    if (next === null) return { kind: "failed" };
    const checked = reviewEvaluation({
      evaluationStatus: next.evaluationStatus,
      evaluation: next.evaluation,
      draft: next.draft,
    });
    return {
      kind: "checked",
      problemCount:
        next.evaluationStatus === "available" ? checked.problemCount : null,
    };
  };

  /** Where focus goes when the Save dialog closes. */
  const closeTarget = useRef<"save" | "heading" | "none">("save");
  const [saveAnnouncement, setSaveAnnouncement] = useState<Announcement | null>(
    null,
  );
  const groupName = session.inputs.group?.name ?? null;
  const save = useScheduleSave({
    client,
    locale,
    sessionId: session.sessionId,
    createKey,
    isCurrent,
    onSaved: (saved) => {
      closeTarget.current = "none";
      onSaved(saved, groupName);
    },
    onEvaluation,
    onInvalid: (violations) => {
      closeTarget.current = "heading";
      setSaveAnnouncement((previous) => ({
        id: (previous?.id ?? 0) + 1,
        message: copy.saveInvalidAnnounced.replace(
          "{count}",
          String(violations.length),
        ),
      }));
    },
    onProblem: (problem) => {
      closeTarget.current = "none";
      writes.reportProblem(problem);
    },
  });

  const openSave = () => {
    if (writes.isBusy() || stale || review.saveBlocker !== null) return;
    if (!session.evaluation) return;
    closeTarget.current = "save";
    save.open(session.evaluation);
  };

  const loadLatest = async () => {
    if (await onReload()) writes.resume();
  };

  const days = plannerDays(session);
  const optionsTrip: OptionsTrip = {
    client,
    participants: session.inputs.participants,
    group: session.inputs.scope === "group",
    quantities: session.mode === "agent",
    rejections: writes.rejections,
  };
  const tripDates = session.inputs.days.map(({ date }) => ({
    date,
    full: stopsOn(date).length >= MAX_STOPS_PER_DATE,
  }));
  const pickerTitle = (target: PickerTarget) => {
    if (target.kind === "add") return copy.pickerTitle;
    const { date, index } = target.position;
    const number = days.find((day) => day.date === date)!.firstNumber + index;
    return copy.pickerReplaceTitle.replace("{n}", String(number));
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
          {agentMode && open && session.mode === "agent" && (
            <AgentPanel
              client={client}
              accountId={accountId}
              session={session}
              blocked={writes.busy || stale}
              createKey={createKey}
              isCurrent={isCurrent}
              onRunStarted={onRunStarted}
              onRefresh={onRecheck}
              onClosed={onClosed}
              onSessionProblem={onSessionProblem}
            />
          )}
          {days.map((day) => (
            <DayCard
              key={day.date}
              {...day}
              disabled={disabled}
              tripDates={tripDates}
              trip={optionsTrip}
              syncToken={syncToken}
              actions={stopActions}
              stopNotes={review.stopNotes}
              stopCosts={
                session.mode === "agent" ? review.stopCosts : undefined
              }
              onAddStop={(date) => openPicker({ kind: "add", date })}
            />
          ))}
        </div>
        <div data-testid="planner-review" className="min-w-0 lg:col-span-2">
          {open && (
            <ReviewPanel
              review={review}
              unknownCostStops={
                session.mode === "agent" ? review.unknownCostStops : undefined
              }
              stopName={stopTitle}
              blocked={writes.busy ? "writing" : stale ? "stale" : null}
              onGoToStop={goToStop}
              onRecheck={recheck}
              onSave={openSave}
            />
          )}
        </div>
      </div>
      {picker && (
        <PlacePicker
          client={client}
          title={pickerTitle(picker)}
          openerFocusKey={
            picker.kind === "add"
              ? addStopFocusKey(picker.date)
              : stopFocusKey(picker.position, "replace")
          }
          onPick={pickPlace}
          onClose={() => setPicker(null)}
        />
      )}
      {open && (
        <SummaryBar review={review} onView={() => focusKey("review-heading")} />
      )}
      <SaveScheduleDialog
        dialog={save.dialog}
        status={save.status}
        draft={session.draft}
        groupName={groupName}
        onConfirm={() => void save.confirm()}
        onCancel={save.close}
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          if (closeTarget.current === "save") focusKey("review-save");
          if (closeTarget.current === "heading") focusKey("review-heading");
        }}
      />
      <LiveAnnouncer
        announcement={writes.announcement}
        testId="planner-announcer"
      />
      <LiveAnnouncer announcement={saveAnnouncement} testId="save-announcer" />
    </div>
  );
}
