import {
  keepPreviousData,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { Link, useLocation, useNavigate, useParams } from "react-router";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { type PickerPlace } from "../api/plansApi";
import {
  evaluateSharedScheduleEdit,
  getSchedule,
  schedulesQueryKeys,
  updateSharedSchedule,
} from "../api/schedulesApi";
import {
  sharedScheduleEvaluation,
  type SharedScheduleEvaluation,
} from "../api/scheduleSchemas";
import { plansMessages } from "../locales/messages";
import { PlacePicker } from "../ui/PlacePicker";
import {
  planAccess,
  usePlanRequestOutcome,
  type PlanAccessProps,
} from "../model/planAccess";
import {
  addStopToDay,
  enterConflictRecovery,
  hydrateSharedScheduleProposal,
  isProposalDirty,
  moveStopToDay,
  removeStop,
  reorderStop,
  replaceStopPlace,
  serializeSharedScheduleProposal,
  updateParticipantSelections,
  updateStopTime,
  type SharedEditConflictState,
  type SharedScheduleProposal,
} from "../model/sharedScheduleEdits";
import { describeTrip } from "../model/tripLabels";
import { PlanAccessGate } from "../ui/PlanAccessGate";
import { SharedEditConflictView } from "../ui/SharedEditConflictView";
import { SharedEditEvaluationPanel } from "../ui/SharedEditEvaluationPanel";
import { SharedEditReviewDialog } from "../ui/SharedEditReviewDialog";
import { usePageHeading } from "../ui/usePageHeading";

export type SharedScheduleEditPageProps = PlanAccessProps;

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

function parseTimeInput(value: string): number | null {
  const [h, m] = value.split(":").map(Number);
  if (Number.isNaN(h) || Number.isNaN(m)) return null;
  if (h < 0 || h > 23 || m < 0 || m > 59) return null;
  return h * 60 + m;
}

function formatTimeInput(minute: number): string {
  const clamped = ((minute % 1440) + 1440) % 1440;
  const h = String(Math.floor(clamped / 60)).padStart(2, "0");
  const m = String(clamped % 60).padStart(2, "0");
  return `${h}:${m}`;
}

export function SharedScheduleEditPage(props: SharedScheduleEditPageProps) {
  const { client, account } = props;
  const { scheduleId = "" } = useParams();
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const location = useLocation();
  const navigate = useNavigate();
  const [returnTo] = useState(() => readReturnTo(location.state));

  const access = planAccess(props);
  const accountId = account?.id ?? "";
  const query = useQuery({
    queryKey: schedulesQueryKeys.one(accountId, locale, scheduleId),
    queryFn: ({ signal }) =>
      getSchedule(client, scheduleId, { locale, signal }),
    enabled: access === "eligible",
    placeholderData: keepPreviousData,
    retry: false,
    gcTime: 0,
  });

  const kind = usePlanRequestOutcome(query.error, props);
  const schedule = query.data;
  const [accessLostOutcome, setAccessLostOutcome] = useState<
    "denied" | "notFound" | null
  >(null);
  const load =
    accessLostOutcome ??
    (kind === "accessDenied"
      ? "denied"
      : schedule
        ? "ready"
        : kind === "scheduleNotFound"
          ? "notFound"
          : query.isError
            ? "error"
            : "pending");

  const [draftProposal, setProposal] = useState<SharedScheduleProposal | null>(
    null,
  );
  const [evaluation, setEvaluation] = useState<SharedScheduleEvaluation | null>(
    null,
  );
  const [hasStaleReview, setHasStaleReview] = useState(false);
  const [isChecking, setIsChecking] = useState(false);
  const [isUnavailable, setIsUnavailable] = useState(false);
  const [reviewOpen, setReviewOpen] = useState(false);
  const [previousTotalVnd, setPreviousTotalVnd] = useState<number | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [conflict, setConflict] = useState<SharedEditConflictState | null>(
    null,
  );
  const [isReapplying, setIsReapplying] = useState(false);
  const [lostResponse, setLostResponse] = useState(false);
  const [moveTargetStopId, setMoveTargetStopId] = useState<string | null>(null);
  const [replaceTargetStop, setReplaceTargetStop] = useState<{
    stopId: string;
    position: number;
  } | null>(null);
  const [leavePromptOpen, setLeavePromptOpen] = useState(false);
  const moveOpenerRef = useRef<HTMLButtonElement | null>(null);
  const issueSummaryRef = useRef<HTMLHeadingElement | null>(null);
  const conflictHeadingRef = useRef<HTMLHeadingElement | null>(null);
  const queryClient = useQueryClient();

  const proposal =
    kind === "accessDenied" || kind === "scheduleNotFound"
      ? null
      : draftProposal &&
          schedule &&
          draftProposal.scheduleId === schedule.scheduleId &&
          draftProposal.revision ===
            (schedule.sharedEdit?.revision ?? schedule.revision)
        ? draftProposal
        : schedule && schedule.sharedEdit?.state === "editable"
          ? hydrateSharedScheduleProposal(schedule)
          : null;

  function updateProposal(
    updater: (current: SharedScheduleProposal) => SharedScheduleProposal,
  ) {
    setProposal((prev) => {
      const base = prev ?? proposal;
      return base ? updater(base) : null;
    });
    if (evaluation) {
      setEvaluation(null);
      setHasStaleReview(true);
    }
    setIsUnavailable(false);
  }

  function handleAccessLoss(err: unknown): boolean {
    if (!(err instanceof ApiError)) return false;
    if (err.status === 401 || err.status === 403 || err.status === 404) {
      setProposal(null);
      setEvaluation(null);
      setConflict(null);
      setLostResponse(false);
      setReviewOpen(false);
      setAccessLostOutcome(err.status === 404 ? "notFound" : "denied");
      return true;
    }
    return false;
  }

  async function handleStaleRevision() {
    if (!proposal) return;
    setReviewOpen(false);
    setEvaluation(null);
    try {
      const latest = await getSchedule(client, scheduleId, {
        locale,
        signal: new AbortController().signal,
      });
      queryClient.setQueryData(
        schedulesQueryKeys.one(accountId, locale, scheduleId),
        latest,
      );
      const next = enterConflictRecovery({ proposal }, latest);
      setConflict(next.conflict);
      setIsReapplying(false);
      setTimeout(() => conflictHeadingRef.current?.focus(), 0);
    } catch (err) {
      if (handleAccessLoss(err)) return;
      setLostResponse(true);
    }
  }

  async function handleRefreshLatest() {
    try {
      const latest = await getSchedule(client, scheduleId, {
        locale,
        signal: new AbortController().signal,
      });
      queryClient.setQueryData(
        schedulesQueryKeys.one(accountId, locale, scheduleId),
        latest,
      );
      setProposal(hydrateSharedScheduleProposal(latest));
      setEvaluation(null);
      setLostResponse(false);
    } catch (err) {
      handleAccessLoss(err);
    }
  }

  async function handleCheckAndReview() {
    if (!proposal || isChecking) return;
    setIsChecking(true);
    setIsUnavailable(false);
    setHasStaleReview(false);
    try {
      const res = await evaluateSharedScheduleEdit(
        client,
        scheduleId,
        serializeSharedScheduleProposal(proposal),
        { locale },
      );
      setEvaluation(res);
      setPreviousTotalVnd(null);
      if (res.violations.length > 0 || !res.reviewDigest) {
        setTimeout(() => issueSummaryRef.current?.focus(), 0);
      } else {
        setReviewOpen(true);
      }
    } catch (err) {
      if (handleAccessLoss(err)) return;
      if (err instanceof ApiError && err.status === 503) {
        setIsUnavailable(true);
      } else if (
        err instanceof ApiError &&
        err.status === 409 &&
        (err.problem as { type?: string } | undefined)?.type ===
          "urn:tripmind:problem:shared-schedule-revision-stale"
      ) {
        await handleStaleRevision();
      }
    } finally {
      setIsChecking(false);
    }
  }

  async function handleConfirmUpdate() {
    if (!proposal || !evaluation?.reviewDigest || isSubmitting) return;
    setIsSubmitting(true);
    try {
      const updated = await updateSharedSchedule(
        client,
        scheduleId,
        {
          ...serializeSharedScheduleProposal(proposal),
          reviewDigest: evaluation.reviewDigest,
        },
        { locale },
      );
      queryClient.setQueryData(
        schedulesQueryKeys.one(accountId, locale, scheduleId),
        updated,
      );
      await queryClient.invalidateQueries({
        queryKey: schedulesQueryKeys.all(accountId),
        exact: false,
      });
      setReviewOpen(false);
      setProposal(null);
      setEvaluation(null);
      navigate(scheduleDetailPath, {
        state: { returnTo, sharedEditUpdated: true },
      });
    } catch (err) {
      if (handleAccessLoss(err)) return;
      if (err instanceof ApiError) {
        const problem = err.problem as
          { type?: string; evaluation?: unknown } | undefined;
        if (
          err.status === 409 &&
          problem?.type ===
            "urn:tripmind:problem:shared-schedule-revision-stale"
        ) {
          await handleStaleRevision();
          return;
        }
        if (
          err.status === 409 &&
          problem?.type ===
            "urn:tripmind:problem:shared-schedule-review-required"
        ) {
          const parsed = sharedScheduleEvaluation.safeParse(problem.evaluation);
          if (parsed.success) {
            setPreviousTotalVnd(evaluation.totalVnd);
            setEvaluation(parsed.data);
            return;
          }
        }
        if (
          err.status === 422 &&
          problem?.type === "urn:tripmind:problem:schedule-invalid"
        ) {
          const parsed = sharedScheduleEvaluation.safeParse(problem.evaluation);
          if (parsed.success) {
            setEvaluation(parsed.data);
            setReviewOpen(false);
            setTimeout(() => issueSummaryRef.current?.focus(), 0);
            return;
          }
        }
        if (err.status === 503) {
          setReviewOpen(false);
          setIsUnavailable(true);
        }
      } else {
        setReviewOpen(false);
        setLostResponse(true);
      }
    } finally {
      setIsSubmitting(false);
    }
  }

  function handleGoToStop(stopId: string) {
    const el = document.querySelector<HTMLElement>(
      `[data-stop-id="${stopId}"]`,
    );
    el?.focus();
    el?.scrollIntoView?.({ block: "center" });
  }

  const dirty = proposal ? isProposalDirty(proposal) : false;

  useEffect(() => {
    if (!dirty) return;
    const onBeforeUnload = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", onBeforeUnload);
    return () => window.removeEventListener("beforeunload", onBeforeUnload);
  }, [dirty]);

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

  const heading = usePageHeading(
    trip
      ? copy.sharedEditDocumentTitle.replace("{dates}", trip.dates)
      : copy.scheduleTitle,
  );

  const scheduleDetailPath = `/schedules/${encodeURIComponent(scheduleId)}`;

  function handleBackClick(e: React.MouseEvent<HTMLAnchorElement>) {
    if (!dirty) return;
    e.preventDefault();
    setLeavePromptOpen(true);
  }

  function handleDiscardAndLeave() {
    setLeavePromptOpen(false);
    setProposal(null);
    navigate(scheduleDetailPath, { state: { returnTo } });
  }

  const isEditable = schedule?.sharedEdit?.state === "editable" && proposal;
  const totalStops = proposal
    ? proposal.itinerary.reduce((acc, d) => acc + d.stops.length, 0)
    : 0;

  return (
    <section className="mx-auto w-full max-w-6xl space-y-6">
      <Link
        to={scheduleDetailPath}
        state={{ returnTo }}
        onClick={handleBackClick}
        className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
      >
        {copy.sharedEditBackToSchedule}
      </Link>
      <h1 ref={heading} tabIndex={-1} className="text-3xl font-bold">
        {trip?.dates ?? copy.scheduleTitle}
      </h1>
      <PlanAccessGate
        access={access}
        load={load}
        onRetry={() => void query.refetch()}
        notFound={{
          title: copy.scheduleNotFoundTitle,
          body: copy.scheduleNotFoundBody,
          to: returnTo,
          label: copy.scheduleBackToSaved,
        }}
      >
        {lostResponse && (
          <div
            role="alert"
            className="space-y-3 rounded-[var(--radius-surface)] border border-[var(--danger)]/40 bg-[var(--surface)] p-5"
          >
            <p className="text-sm">{copy.sharedEditLostResponseBody}</p>
            <Button type="button" onClick={() => void handleRefreshLatest()}>
              {copy.sharedEditRefreshLatest}
            </Button>
          </div>
        )}
        {conflict && (
          <SharedEditConflictView
            copy={copy}
            latestSchedule={conflict.latestSchedule}
            attemptedProposal={conflict.attemptedProposal}
            isReapplying={isReapplying}
            headingRef={conflictHeadingRef}
            onStartFromLatest={() => {
              setProposal(
                hydrateSharedScheduleProposal(conflict.latestSchedule),
              );
              setIsReapplying(true);
            }}
          />
        )}
        {schedule && trip && !isEditable && (
          <div className="space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)]/40 bg-[var(--surface)] p-5">
            <p className="font-semibold">{trip.scope}</p>
            <p className="text-sm text-[var(--muted)]">
              {schedule.scope === "individual"
                ? copy.scheduleReadOnlyIndividual
                : schedule.sharedEdit?.state === "tripDatePast"
                  ? copy.scheduleReadOnlyPast
                  : copy.scheduleReadOnly}
            </p>
          </div>
        )}

        {schedule && trip && isEditable && (
          <>
            <p className="font-semibold">{trip.scope}</p>
            <div className="grid grid-cols-1 gap-6 lg:grid-cols-[3fr_2fr] lg:items-start">
              <div className="space-y-4">
                {totalStops === 0 && (
                  <div className="space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)]/40 bg-[var(--surface)] p-5">
                    <p className="text-sm text-[var(--muted)]">
                      {copy.sharedEditEmptyItinerary}
                    </p>
                    {proposal.days[0] && (
                      <Button
                        type="button"
                        onClick={() =>
                          updateProposal((prev) =>
                            prev
                              ? addStopToDay(
                                  prev,
                                  proposal.days[0].date,
                                  proposal.startingPlace,
                                )
                              : prev,
                          )
                        }
                      >
                        {copy.sharedEditAddStop}
                      </Button>
                    )}
                  </div>
                )}

                {proposal.itinerary.map((day) => (
                  <section
                    key={day.date}
                    className="space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)]/40 bg-[var(--surface)] p-5"
                  >
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <h2 className="text-xl font-bold">{day.date}</h2>
                      <Button
                        type="button"
                        variant="secondary"
                        onClick={() =>
                          updateProposal((prev) =>
                            prev
                              ? addStopToDay(
                                  prev,
                                  day.date,
                                  proposal.startingPlace,
                                )
                              : prev,
                          )
                        }
                      >
                        {copy.sharedEditAddStop}
                      </Button>
                    </div>
                    <ul className="space-y-3">
                      {day.stops.map((stop, idx) => {
                        const placeName =
                          locale === "en" && stop.place.nameEn
                            ? stop.place.nameEn
                            : stop.place.nameVi;
                        const duration = Math.max(
                          1,
                          stop.endMinute - stop.startMinute,
                        );
                        return (
                          <li
                            key={stop.stopId}
                            className="space-y-3 rounded-[var(--radius-control)] border border-[var(--line)]/40 p-4"
                          >
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <h3 className="font-semibold">{placeName}</h3>
                              <div className="flex flex-wrap gap-2">
                                <Button
                                  type="button"
                                  variant="secondary"
                                  disabled={idx === 0}
                                  onClick={() =>
                                    updateProposal((prev) =>
                                      prev
                                        ? reorderStop(prev, stop.stopId, "up")
                                        : prev,
                                    )
                                  }
                                >
                                  {copy.sharedEditMoveUp}
                                </Button>
                                <Button
                                  type="button"
                                  variant="secondary"
                                  disabled={idx === day.stops.length - 1}
                                  onClick={() =>
                                    updateProposal((prev) =>
                                      prev
                                        ? reorderStop(prev, stop.stopId, "down")
                                        : prev,
                                    )
                                  }
                                >
                                  {copy.sharedEditMoveDown}
                                </Button>
                                {proposal.days.length > 1 && (
                                  <Button
                                    type="button"
                                    variant="secondary"
                                    onClick={(e) => {
                                      moveOpenerRef.current = e.currentTarget;
                                      setMoveTargetStopId(stop.stopId);
                                    }}
                                  >
                                    {copy.sharedEditMoveDay}
                                  </Button>
                                )}
                                <Button
                                  type="button"
                                  variant="secondary"
                                  data-focus-key={`shared-stop-${stop.stopId}-replace`}
                                  onClick={() =>
                                    setReplaceTargetStop({
                                      stopId: stop.stopId,
                                      position: 1,
                                    })
                                  }
                                >
                                  {copy.sharedEditReplaceStop}
                                </Button>
                                <Button
                                  type="button"
                                  variant="secondary"
                                  onClick={() =>
                                    updateProposal((prev) =>
                                      prev
                                        ? removeStop(prev, stop.stopId)
                                        : prev,
                                    )
                                  }
                                >
                                  {copy.sharedEditRemoveStop}
                                </Button>
                              </div>
                            </div>

                            <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
                              <label className="flex flex-col gap-1 text-sm">
                                <span>{copy.sharedEditStartTime}</span>
                                <input
                                  type="time"
                                  value={formatTimeInput(stop.startMinute)}
                                  onChange={(e) => {
                                    const parsed = parseTimeInput(
                                      e.target.value,
                                    );
                                    if (parsed === null) return;
                                    updateProposal((prev) =>
                                      prev
                                        ? updateStopTime(
                                            prev,
                                            stop.stopId,
                                            parsed,
                                            duration,
                                          )
                                        : prev,
                                    );
                                  }}
                                  className="min-h-11 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3"
                                />
                              </label>
                              <label className="flex flex-col gap-1 text-sm">
                                <span>{copy.sharedEditDuration}</span>
                                <input
                                  type="number"
                                  min={1}
                                  value={duration}
                                  onChange={(e) => {
                                    const nextDuration = Number(e.target.value);
                                    if (
                                      !Number.isFinite(nextDuration) ||
                                      nextDuration < 1
                                    )
                                      return;
                                    updateProposal((prev) =>
                                      prev
                                        ? updateStopTime(
                                            prev,
                                            stop.stopId,
                                            stop.startMinute,
                                            nextDuration,
                                          )
                                        : prev,
                                    );
                                  }}
                                  className="min-h-11 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3"
                                />
                              </label>
                              <div className="flex flex-col gap-1 text-sm">
                                <span>{copy.sharedEditEndTime}</span>
                                <span className="inline-flex min-h-11 items-center font-medium">
                                  {formatTimeInput(stop.endMinute)}
                                </span>
                              </div>
                            </div>

                            {stop.selections.map((sel) => (
                              <div
                                key={sel.participantId}
                                className="space-y-2 border-t border-[var(--line)]/20 pt-2"
                              >
                                {sel.options.map((opt) => (
                                  <label
                                    key={opt.optionId}
                                    className="flex flex-wrap items-center justify-between gap-2 text-sm"
                                  >
                                    <span>{opt.name}</span>
                                    <span className="flex items-center gap-2">
                                      <span>{copy.sharedEditQuantity}</span>
                                      <input
                                        type="number"
                                        min={1}
                                        value={opt.quantity}
                                        onChange={(e) => {
                                          const qty = Number(e.target.value);
                                          if (!Number.isFinite(qty) || qty < 1)
                                            return;
                                          updateProposal((prev) =>
                                            prev
                                              ? updateParticipantSelections(
                                                  prev,
                                                  stop.stopId,
                                                  sel.participantId,
                                                  sel.options.map((o) =>
                                                    o.optionId === opt.optionId
                                                      ? { ...o, quantity: qty }
                                                      : o,
                                                  ),
                                                )
                                              : prev,
                                          );
                                        }}
                                        className="min-h-11 w-20 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-2"
                                      />
                                    </span>
                                  </label>
                                ))}
                              </div>
                            ))}
                          </li>
                        );
                      })}
                    </ul>
                    {replaceTargetStop !== null && (
                      <PlacePicker
                        client={client}
                        title={copy.pickerReplaceTitle.replace(
                          "{n}",
                          String(replaceTargetStop.position),
                        )}
                        openerFocusKey={`shared-stop-${replaceTargetStop.stopId}-replace`}
                        onPick={async (place: PickerPlace) => {
                          updateProposal((prev) =>
                            prev
                              ? replaceStopPlace(
                                  prev,
                                  replaceTargetStop.stopId,
                                  {
                                    placeId: place.id,
                                    nameVi: place.nameVi,
                                    nameEn: place.nameEn,
                                    indoorOutdoor: "indoor",
                                    available: true,
                                  },
                                )
                              : prev,
                          );
                          setReplaceTargetStop(null);
                          return null;
                        }}
                        onClose={() => setReplaceTargetStop(null)}
                      />
                    )}
                  </section>
                ))}
              </div>

              <SharedEditEvaluationPanel
                copy={copy}
                evaluation={evaluation}
                isChecking={isChecking}
                isUnavailable={isUnavailable}
                hasStaleReview={hasStaleReview}
                issueSummaryRef={issueSummaryRef}
                onCheck={handleCheckAndReview}
                onOpenReview={() => setReviewOpen(true)}
                onGoToStop={handleGoToStop}
              />
            </div>
          </>
        )}
      </PlanAccessGate>

      <SharedEditReviewDialog
        open={reviewOpen}
        copy={copy}
        evaluation={evaluation}
        previousTotalVnd={previousTotalVnd}
        isSubmitting={isSubmitting}
        onClose={() => setReviewOpen(false)}
        onConfirm={handleConfirmUpdate}
      />

      {moveTargetStopId && proposal && (
        <div
          role="dialog"
          aria-modal="true"
          aria-label={copy.sharedEditMoveDayTitle}
          className="fixed inset-0 z-50 grid place-items-center bg-black/50 p-4"
        >
          <div className="w-full max-w-md space-y-4 rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 shadow-lg">
            <h2 className="text-lg font-bold">{copy.sharedEditMoveDayTitle}</h2>
            <div className="flex flex-col gap-2">
              {proposal.days.map((d) => (
                <Button
                  key={d.date}
                  type="button"
                  variant="secondary"
                  onClick={() => {
                    updateProposal((prev) =>
                      prev
                        ? moveStopToDay(prev, moveTargetStopId, d.date)
                        : prev,
                    );
                    setMoveTargetStopId(null);
                    moveOpenerRef.current?.focus();
                  }}
                >
                  {d.date}
                </Button>
              ))}
            </div>
            <Button
              type="button"
              variant="secondary"
              onClick={() => {
                setMoveTargetStopId(null);
                moveOpenerRef.current?.focus();
              }}
            >
              {copy.sharedEditCancel}
            </Button>
          </div>
        </div>
      )}

      {leavePromptOpen && (
        <div
          role="alertdialog"
          aria-modal="true"
          aria-label={copy.sharedEditLeaveTitle}
          className="fixed inset-0 z-50 grid place-items-center bg-black/50 p-4"
        >
          <div className="w-full max-w-md space-y-4 rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 shadow-lg">
            <h2 className="text-lg font-bold">{copy.sharedEditLeaveTitle}</h2>
            <p className="text-sm text-[var(--muted)]">
              {copy.sharedEditLeaveBody}
            </p>
            <div className="flex flex-wrap justify-end gap-2">
              <Button
                type="button"
                variant="secondary"
                onClick={() => setLeavePromptOpen(false)}
              >
                {copy.sharedEditLeaveStay}
              </Button>
              <Button
                type="button"
                variant="secondary"
                onClick={handleDiscardAndLeave}
              >
                {copy.sharedEditLeaveDiscard}
              </Button>
            </div>
          </div>
        </div>
      )}
      {replaceTargetStop !== null && (
        <PlacePicker
          client={client}
          title={copy.pickerReplaceTitle.replace(
            "{n}",
            String(replaceTargetStop.position),
          )}
          openerFocusKey={`shared-stop-${replaceTargetStop.stopId}-replace`}
          onPick={async (place: PickerPlace) => {
            updateProposal((prev) =>
              prev
                ? replaceStopPlace(prev, replaceTargetStop.stopId, {
                    placeId: place.id,
                    nameVi: place.nameVi,
                    nameEn: place.nameEn,
                    indoorOutdoor: "indoor",
                    available: true,
                  })
                : prev,
            );
            setReplaceTargetStop(null);
            return null;
          }}
          onClose={() => setReplaceTargetStop(null)}
        />
      )}
    </section>
  );
}
