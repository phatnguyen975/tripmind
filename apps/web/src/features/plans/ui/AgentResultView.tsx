import { useId } from "react";
import { Link } from "react-router";
import { formatVnd, useLocale } from "@/shared/i18n";
import { Panel, StatusChip, type StatusTone } from "@/shared/ui";
import type { AgentResult } from "../api/agentRunSchemas";
import { startingPlaceName } from "../api/plansApi";
import type { TripInputs } from "../api/planningSchemas";
import { plansMessages } from "../locales/messages";
import { formatLocalDate } from "../model/formatLocalDate";
import { formatMinute } from "../model/stopTime";
import { NoteItem } from "./NoteList";
import { StopCostList } from "./StopCostList";

type Validation = AgentResult["validation"];
type ResultStop = AgentResult["itinerary"][number]["stops"][number];

const stateTone: Record<Validation["state"], StatusTone> = {
  valid: "success",
  invalid: "error",
  unchecked: "pending",
};

interface Props {
  sessionId: string;
  result: AgentResult;
  /** The trip, whose dates number the days of the result. */
  inputs: TripInputs;
  /** A newer generation is being built. */
  earlier: boolean;
  /** The result is in the draft, so the workspace can review and edit it. */
  offerDraft: boolean;
}

/**
 * The days and stops of a result with the run's own check. Its amounts are
 * not the workspace's evaluation for Save, and reading it changes nothing.
 */
export function AgentResultView({
  sessionId,
  result,
  inputs,
  earlier,
  offerDraft,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const titleId = useId();
  const { state, violations, warnings, spending } = result.validation;
  const places = new Map(
    result.itinerary.flatMap(({ stops }) =>
      stops.map((stop) => [stop.stopId, startingPlaceName(stop.place, locale)]),
    ),
  );
  const label = {
    valid: copy.resultValid,
    invalid: copy.resultInvalid.replace("{count}", String(violations.length)),
    unchecked: copy.resultUnchecked,
  }[state];
  const notes = [
    {
      kind: "violation" as const,
      title: copy.resultViolations,
      items: violations,
    },
    {
      kind: "warning" as const,
      title: copy.resultWarnings,
      items: warnings,
    },
  ];
  const planner = `/plans/${encodeURIComponent(sessionId)}`;

  return (
    <section aria-labelledby={titleId} className="min-w-0 space-y-3">
      <Panel className="space-y-3">
        <h2 id={titleId} className="text-xl font-bold">
          {copy.resultTitle}
        </h2>
        {earlier && <p>{copy.resultEarlier}</p>}
        <p>
          <StatusChip tone={stateTone[state]} label={label} />
        </p>
        {state === "unchecked" && <p>{copy.resultPreviewNote}</p>}
        {notes.map(
          ({ kind, title, items }) =>
            items.length > 0 && (
              <div key={kind} className="space-y-2">
                <h3 className="font-bold">{title}</h3>
                <ul className="space-y-2">
                  {items.map((item, index) => {
                    const place = item.stopId && places.get(item.stopId);
                    return (
                      <NoteItem
                        key={index}
                        kind={kind}
                        note={{
                          code: item.code,
                          message: item.message,
                          stopId: item.stopId ?? null,
                          date: item.date ?? null,
                          civilDate: item.civilDate ?? null,
                          // A result's stops are not editable here.
                          goToStopId: null,
                        }}
                        action={
                          place ? (
                            <p className="break-words text-[var(--muted)]">
                              {copy.resultStopPlace.replace("{place}", place)}
                            </p>
                          ) : undefined
                        }
                      />
                    );
                  })}
                </ul>
              </div>
            ),
        )}
      </Panel>
      {result.itinerary.every(({ stops }) => stops.length === 0) && (
        <p>{copy.resultNoStops}</p>
      )}
      {result.itinerary.map((day) => {
        const number =
          inputs.days.findIndex(({ date }) => date === day.date) + 1;
        const date = formatLocalDate(day.date, locale);
        // A date that left the trip has no day number.
        const heading =
          number > 0
            ? copy.dayLabel
                .replace("{n}", String(number))
                .replace("{date}", date)
            : date;
        return (
          <Panel key={day.date} className="space-y-3">
            <h3 className="text-lg font-bold">{heading}</h3>
            <ol aria-label={heading} className="space-y-4">
              {day.stops.map((stop) => (
                <ResultStopItem
                  key={stop.stopId}
                  stop={stop}
                  spending={spending}
                />
              ))}
            </ol>
          </Panel>
        );
      })}
      {spending && <RunCheckSpending spending={spending} />}
      {offerDraft && (
        <p className="flex flex-wrap gap-x-6">
          {[copy.resultReviewSave, copy.resultEdit].map((action) => (
            <Link
              key={action}
              to={planner}
              className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
            >
              {action}
            </Link>
          ))}
        </p>
      )}
    </section>
  );
}

/** One stop of a result, with what each traveler spends when it is known. */
function ResultStopItem({
  stop,
  spending,
}: {
  stop: ResultStop;
  spending: Validation["spending"];
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const nameId = useId();
  const name = startingPlaceName(stop.place, locale);
  const costs = spending?.stops
    .find(({ stopId }) => stopId === stop.stopId)
    ?.costs.flatMap((cost) => {
      const person = spending.participants.find(
        ({ participantId }) => participantId === cost.participantId,
      );
      return person
        ? [
            {
              participantId: cost.participantId,
              name: person.displayName,
              amountVnd: cost.totalVnd,
            },
          ]
        : [];
    });
  return (
    <li
      aria-labelledby={nameId}
      className="min-w-0 space-y-1 border-s-4 border-[var(--route)] ps-3"
    >
      <p className="font-semibold">
        {formatMinute(stop.startMinute, locale)}–
        {formatMinute(stop.endMinute, locale)}
      </p>
      <p className="flex flex-wrap items-center gap-2">
        <strong id={nameId} className="min-w-0 break-words">
          {name}
        </strong>
        <StatusChip
          label={
            stop.place.indoorOutdoor === "indoor"
              ? copy.proposalIndoor
              : copy.proposalOutdoor
          }
        />
        {!stop.place.available && (
          <StatusChip tone="pending" label={copy.notAvailable} />
        )}
      </p>
      {costs && costs.length > 0 && <StopCostList place={name} costs={costs} />}
    </li>
  );
}

/** The amounts of the run's check, named apart from the estimate for Save. */
function RunCheckSpending({
  spending,
}: {
  spending: NonNullable<Validation["spending"]>;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const titleId = useId();
  return (
    <section aria-labelledby={titleId}>
      <Panel className="space-y-3">
        <h3 id={titleId} className="text-lg font-bold">
          {copy.resultSpendingTitle}
        </h3>
        <ul className="space-y-2">
          {spending.participants.map((person) => (
            <li
              key={person.participantId}
              className="flex flex-wrap items-center gap-x-3 gap-y-1"
            >
              <span className="break-words font-semibold">
                {person.displayName}
              </span>
              <span>{formatVnd(person.estimateVnd, locale)}</span>
              {!person.complete && (
                <StatusChip tone="pending" label={copy.reviewIncomplete} />
              )}
              {person.exceedsApplicableCap && (
                <StatusChip tone="error" label={copy.reviewOverCap} />
              )}
            </li>
          ))}
        </ul>
        <p className="border-t border-[var(--line)] pt-3 font-bold">
          {copy.resultTotal.replace(
            "{amount}",
            formatVnd(spending.totalVnd, locale),
          )}
        </p>
        <p className="text-sm text-[var(--muted)]">{copy.resultSpendingNote}</p>
      </Panel>
    </section>
  );
}
