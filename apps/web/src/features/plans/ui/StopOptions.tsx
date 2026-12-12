import { useQuery } from "@tanstack/react-query";
import { useId, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { formatVnd, useLocale } from "@/shared/i18n";
import { Button, Spinner } from "@/shared/ui";
import type { DraftStop, TripInputs } from "../api/planningSchemas";
import { getPlannedPlace, plansQueryKeys } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import type { CommitOutcome } from "../model/commitOutcome";
import type { StopPosition } from "../model/draftEdits";
import { stopFocusKey } from "../model/focusKeys";
import { describePlanningProblem } from "../model/planningProblem";
import { QuantityField } from "./QuantityField";

const checkboxClass = "h-5 w-5 accent-[var(--action)]";
const PLACE_STALE_MS = 5 * 60_000;

/** What a stop's options panel needs from the trip. */
export interface OptionsTrip {
  client: HttpClient;
  participants: TripInputs["participants"];
  group: boolean;
  /** An Agent draft takes a quantity of each selected add-on. */
  quantities: boolean;
  /** The last rejected write, so only its field returns to the stored one. */
  rejected: { count: number; key: string };
}

export type QuantityCommit = (
  position: StopPosition,
  change: {
    participantId: string;
    optionId: string;
    quantity: number;
    /** Focused after the write: the quantity field. */
    focusKey: string;
  },
) => CommitOutcome;

export type OptionChange = (
  position: StopPosition,
  change: {
    participantIds: string[];
    optionId: string;
    selected: boolean;
    /** Focused after the stored write. */
    focusKey: string;
    /** Focused after a rejection: the changed checkbox. */
    rejectedFocusKey: string;
  },
) => void;

interface OptionRow {
  id: string;
  name: string;
  priceVnd: number | null;
  relation: "coversVisit" | "addOn" | "unresolved" | null;
  /** The option left the release; it can only be cleared. */
  retired: boolean;
}

interface Props {
  stop: DraftStop;
  position: StopPosition;
  trip: OptionsTrip;
  disabled: boolean;
  onChange: OptionChange;
  onCommitQuantity: QuantityCommit;
}

function quantityOf(
  stop: DraftStop,
  participantId: string,
  optionId: string,
): number {
  const selection = stop.selections.find(
    (item) => item.participantId === participantId,
  );
  return (
    selection?.options.find((option) => option.optionId === optionId)
      ?.quantity ?? 1
  );
}

/**
 * The priced options of a stop, chosen for each participant. The place's
 * details are read when the panel is first opened.
 */
export function StopOptions({
  stop,
  position,
  trip,
  disabled,
  onChange,
  onCommitQuantity,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const id = useId();
  const [opened, setOpened] = useState(false);
  const placeId = stop.place.placeId;
  const placeGone = !stop.place.available;
  const details = useQuery({
    queryKey: plansQueryKeys.place(placeId),
    queryFn: ({ signal }) => getPlannedPlace(trip.client, placeId, signal),
    enabled: opened && !placeGone,
    staleTime: PLACE_STALE_MS,
  });
  const notFound =
    details.isError &&
    describePlanningProblem(details.error).kind === "placeNotFound";
  const unavailable = placeGone || notFound;

  const chosen = new Map(
    stop.selections.map((item) => [
      item.participantId,
      new Set(item.options.map((option) => option.optionId)),
    ]),
  );
  const selectedFacts = new Map(
    stop.selections
      .flatMap((item) => item.options)
      .map((option) => [option.optionId, option]),
  );
  const count = stop.selections.reduce(
    (total, item) => total + item.options.length,
    0,
  );

  // Current options first, then selected options the release no longer
  // offers, so they can still be cleared.
  const current = details.data?.pricedOptions ?? [];
  const known = details.isSuccess || unavailable;
  const rows: OptionRow[] = known
    ? [
        ...current.map((option) => ({
          id: option.id,
          name: option.name,
          priceVnd: option.priceVnd,
          relation: option.visitChargeRelation,
          retired: false,
        })),
        ...[...selectedFacts.values()]
          .filter(
            (option) => !current.some((item) => item.id === option.optionId),
          )
          .map((option) => ({
            id: option.optionId,
            name: option.name,
            priceVnd: option.priceVnd,
            relation: option.visitChargeRelation,
            retired: true,
          })),
      ]
    : [];

  const summaryKey = stopFocusKey(position, "options");
  const change = (
    row: OptionRow,
    participantIds: string[],
    selected: boolean,
    boxKey: string,
  ) => {
    const usable = !row.retired && row.relation !== "unresolved";
    onChange(position, {
      participantIds,
      optionId: row.id,
      selected,
      // A cleared option that can't be chosen again leaves its box disabled
      // or its row gone, so focus then goes to the panel's summary.
      focusKey: usable ? boxKey : summaryKey,
      rejectedFocusKey: boxKey,
    });
  };

  return (
    <details
      className="rounded-[var(--radius-control)] border border-[var(--line)]"
      onToggle={(event) => {
        if (event.currentTarget.open) setOpened(true);
      }}
    >
      <summary
        data-focus-key={summaryKey}
        className="flex min-h-11 cursor-pointer items-center px-3 font-semibold"
      >
        {copy.options.replace("{count}", String(count))}
      </summary>
      <div className="space-y-3 border-t border-[var(--line)] p-3">
        {unavailable && (
          <p className="text-sm text-[var(--muted)]">
            {copy.optionsUnavailable}
          </p>
        )}
        {details.isPending && opened && !placeGone && (
          <Spinner label={copy.loading} />
        )}
        {details.isError && !notFound && (
          <div className="space-y-2">
            <p className="text-sm font-medium text-[var(--error)]">
              {copy.optionsError}
            </p>
            <Button onClick={() => void details.refetch()}>
              {copy.tryAgain}
            </Button>
          </div>
        )}
        {rows.map((row) => {
          const usable = !row.retired && row.relation !== "unresolved";
          const noteId = `${id}-${row.id}-note`;
          const holders = trip.participants.filter((participant) =>
            chosen.get(participant.participantId)?.has(row.id),
          );
          const everyone = trip.group && trip.participants.length > 1 && usable;
          const allKey = stopFocusKey(position, `opt:${row.id}:all`);
          const counted =
            trip.quantities && !row.retired && row.relation === "addOn";
          return (
            <div
              key={row.id}
              className="space-y-1 border-t border-[var(--line)] pt-3 first-of-type:border-t-0 first-of-type:pt-0"
            >
              <p className="font-semibold">{row.name}</p>
              <p id={noteId} className="text-sm text-[var(--muted)]">
                {row.retired
                  ? copy.notAvailable
                  : [
                      row.priceVnd === null
                        ? null
                        : formatVnd(row.priceVnd, locale),
                      row.relation === null ? null : copy[row.relation],
                    ]
                      .filter(Boolean)
                      .join(" · ")}
              </p>
              <fieldset className="min-w-0" aria-describedby={noteId}>
                {/* The legend reads "Applies to" and also names the option
                    for assistive technology, in one text so no space is
                    added before the colon. */}
                <legend className="text-sm text-[var(--muted)]">
                  <span aria-hidden="true">{copy.applyTo}</span>
                  <span className="sr-only">
                    {`${copy.applyTo}: ${row.name}`}
                  </span>
                </legend>
                <div className="flex flex-wrap gap-x-4">
                  {everyone && (
                    <label className="inline-flex min-h-11 items-center gap-2">
                      <input
                        type="checkbox"
                        data-focus-key={allKey}
                        checked={holders.length === trip.participants.length}
                        disabled={disabled}
                        onChange={(event) =>
                          change(
                            row,
                            trip.participants.map((item) => item.participantId),
                            event.target.checked,
                            allKey,
                          )
                        }
                        className={checkboxClass}
                      />
                      {copy.everyone}
                    </label>
                  )}
                  {trip.participants.map((participant) => {
                    const checked = holders.includes(participant);
                    const boxKey = stopFocusKey(
                      position,
                      `opt:${row.id}:${participant.participantId}`,
                    );
                    return (
                      <label
                        key={participant.participantId}
                        className="inline-flex min-h-11 items-center gap-2"
                      >
                        <input
                          type="checkbox"
                          data-focus-key={boxKey}
                          checked={checked}
                          // An option that can't be chosen can still be cleared.
                          disabled={disabled || (!usable && !checked)}
                          onChange={(event) =>
                            change(
                              row,
                              [participant.participantId],
                              event.target.checked,
                              boxKey,
                            )
                          }
                          className={checkboxClass}
                        />
                        {participant.displayName}
                      </label>
                    );
                  })}
                </div>
              </fieldset>
              {counted &&
                holders.map((participant) => {
                  const { participantId } = participant;
                  const focusKey = stopFocusKey(
                    position,
                    `qty:${row.id}:${participantId}`,
                  );
                  return (
                    <QuantityField
                      key={participantId}
                      person={participant.displayName}
                      option={row.name}
                      stored={quantityOf(stop, participantId, row.id)}
                      disabled={disabled}
                      rejected={trip.rejected}
                      focusKey={focusKey}
                      onCommit={(quantity) =>
                        onCommitQuantity(position, {
                          participantId,
                          optionId: row.id,
                          quantity,
                          focusKey,
                        })
                      }
                    />
                  );
                })}
            </div>
          );
        })}
      </div>
    </details>
  );
}
