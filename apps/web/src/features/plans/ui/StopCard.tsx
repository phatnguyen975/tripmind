import { useSortable } from "@dnd-kit/sortable";
import { CSS } from "@dnd-kit/utilities";
import { GripVertical } from "lucide-react";
import { DropdownMenu } from "radix-ui";
import { useId, useState, type KeyboardEvent } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, inputBaseClasses, StatusChip } from "@/shared/ui";
import type { DraftStop, TripWindow } from "../api/planningSchemas";
import { startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import { dayHeading } from "../model/dayHeading";
import type { StopPosition } from "../model/draftEdits";
import type { CommitOutcome } from "../model/commitOutcome";
import { stopFocusKey } from "../model/focusKeys";
import type { StopCost, StopNotes } from "../model/evaluationReview";
import { clockTime, formatMinute, timeToMinute } from "../model/stopTime";
import { StopNoteList } from "./NoteList";
import { StopCostList } from "./StopCostList";
import {
  StopOptions,
  type OptionChange,
  type OptionsTrip,
  type QuantityCommit,
} from "./StopOptions";

export type TimeCommit = (
  position: StopPosition,
  times: { startMinute: number; durationMin: number },
  control: "start" | "duration",
) => CommitOutcome;

/** What a stop's controls do; each one stores the whole draft. */
export interface StopActions {
  commitTimes: TimeCommit;
  /** Swaps the stop with its neighbour in the date's order. */
  move: (position: StopPosition, offset: -1 | 1) => void;
  /** Moves the stop to another place in the date's order, as a drag does. */
  reorder: (position: StopPosition, toIndex: number) => void;
  /** Appends the stop to another trip date. */
  moveToDay: (position: StopPosition, date: string) => void;
  replace: (position: StopPosition) => void;
  remove: (position: StopPosition) => void;
  setOption: OptionChange;
  setQuantity: QuantityCommit;
}

/** A trip date the stop can move to. */
export interface MoveTarget {
  date: string;
  full: boolean;
}

interface Props {
  stop: DraftStop;
  position: StopPosition;
  /** The number of stops on the stop's date. */
  count: number;
  /** The stop's number across the whole trip. */
  number: number;
  /** The date's window, or null for a date no longer in the trip. */
  window: TripWindow | null;
  /** The other trip dates. */
  moveTargets: MoveTarget[];
  trip: OptionsTrip;
  disabled: boolean;
  /** Changes when the fields must show the stored times again. */
  syncToken: string;
  actions: StopActions;
  /** The stop's violations and warnings from the shown evaluation. */
  notes?: StopNotes;
  /** An Agent stop's amount for each traveler. */
  costs?: StopCost[];
}

export function StopCard({
  stop,
  position,
  count,
  number,
  window,
  moveTargets,
  trip,
  disabled,
  syncToken,
  actions,
  notes,
  costs,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const name = startingPlaceName(stop.place, locale);
  // Dragging is a pointer-only extra; Up, Down and Move to day are the
  // keyboard path, so the handle stays out of the accessibility tree.
  const {
    setNodeRef,
    setActivatorNodeRef,
    listeners,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: stop.stopId, disabled });
  return (
    <li
      ref={setNodeRef}
      data-stop-id={stop.stopId}
      // Go to stop moves focus here.
      tabIndex={-1}
      style={{ transform: CSS.Translate.toString(transform), transition }}
      className={`relative flex flex-col gap-3 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-3 sm:flex-row sm:p-4 ${isDragging ? "z-10 shadow-[var(--overlay-shadow)]" : ""}`}
    >
      <div className="flex shrink-0 flex-row items-center gap-2 sm:flex-col">
        <span
          aria-hidden="true"
          className="flex size-8 items-center justify-center rounded-full bg-[var(--soft)] font-bold"
        >
          {number}
        </span>
        <span
          ref={setActivatorNodeRef}
          aria-hidden="true"
          data-drag-handle
          title={copy.dragHandle.replace("{place}", name)}
          className={`flex size-11 touch-none items-center justify-center rounded text-[var(--muted)] ${disabled ? "cursor-not-allowed opacity-55" : "cursor-grab"}`}
          {...listeners}
        >
          <GripVertical size={18} />
        </span>
      </div>
      <div className="min-w-0 flex-1 space-y-3">
        <h3 className="text-lg font-bold break-words">
          <span className="sr-only">
            {copy.stopNumber.replace("{n}", String(number))}:{" "}
          </span>
          {name}
        </h3>
        <p className="flex flex-wrap gap-2">
          <StatusChip label={copy[stop.place.indoorOutdoor]} />
          {!stop.place.available && (
            <StatusChip tone="error" label={copy.notAvailable} />
          )}
        </p>
        <StopTimes
          stop={stop}
          position={position}
          window={window}
          disabled={disabled}
          syncToken={syncToken}
          onCommitTimes={actions.commitTimes}
        />
        <p>
          {copy.endsAt.replace("{time}", formatMinute(stop.endMinute, locale))}
        </p>
        <StopOptions
          stop={stop}
          position={position}
          trip={trip}
          disabled={disabled}
          onChange={actions.setOption}
          onCommitQuantity={actions.setQuantity}
        />
        {costs && costs.length > 0 && (
          <StopCostList place={name} costs={costs} />
        )}
        <div className="flex flex-wrap gap-2">
          <Button
            aria-label={copy.moveUpName.replace("{place}", name)}
            data-focus-key={stopFocusKey(position, "up")}
            disabled={disabled || position.index === 0}
            onClick={() => actions.move(position, -1)}
          >
            {copy.moveUp}
          </Button>
          <Button
            aria-label={copy.moveDownName.replace("{place}", name)}
            data-focus-key={stopFocusKey(position, "down")}
            disabled={disabled || position.index === count - 1}
            onClick={() => actions.move(position, 1)}
          >
            {copy.moveDown}
          </Button>
          {/* A modal menu would hide the page while its controls stay
              focusable. */}
          <DropdownMenu.Root modal={false}>
            <DropdownMenu.Trigger asChild>
              <Button
                data-focus-key={stopFocusKey(position, "moveDay")}
                disabled={disabled || moveTargets.length === 0}
              >
                {copy.moveToDay}
              </Button>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <DropdownMenu.Content
                align="start"
                sideOffset={6}
                className="z-50 min-w-56 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-1 text-[var(--text)] shadow-[var(--overlay-shadow)]"
              >
                {moveTargets.map((target) => {
                  const heading = dayHeading(target.date, locale);
                  return (
                    <DropdownMenu.Item
                      key={target.date}
                      disabled={target.full}
                      onSelect={() => actions.moveToDay(position, target.date)}
                      className="flex min-h-[44px] cursor-pointer items-center rounded-[0.35rem] px-3 py-2 text-sm font-medium outline-none data-[disabled]:cursor-not-allowed data-[disabled]:text-[var(--muted)] data-[highlighted]:bg-[var(--soft)]"
                    >
                      {target.full
                        ? `${heading} · ${copy.dateFullShort}`
                        : heading}
                    </DropdownMenu.Item>
                  );
                })}
              </DropdownMenu.Content>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
          <Button
            data-focus-key={stopFocusKey(position, "replace")}
            disabled={disabled}
            onClick={() => actions.replace(position)}
          >
            {copy.replace}
          </Button>
          <Button
            variant="destructive"
            aria-label={copy.removeName.replace("{place}", name)}
            data-focus-key={stopFocusKey(position, "remove")}
            disabled={disabled}
            onClick={() => actions.remove(position)}
          >
            {copy.remove}
          </Button>
        </div>
        <div data-stop-problems={stop.stopId}>
          <StopNoteList
            violations={notes?.violations ?? []}
            warnings={notes?.warnings ?? []}
          />
        </div>
      </div>
    </li>
  );
}

function StopTimes({
  stop,
  position,
  window,
  disabled,
  syncToken,
  onCommitTimes,
}: {
  stop: DraftStop;
  position: StopPosition;
  window: TripWindow | null;
  disabled: boolean;
  syncToken: string;
  onCommitTimes: TimeCommit;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const id = useId();
  const storedStart = clockTime(stop.startMinute);
  const storedDuration = String(stop.endMinute - stop.startMinute);
  const [start, setStart] = useState(storedStart);
  const [duration, setDuration] = useState(storedDuration);
  // The fields follow the stored times without remounting, so the edited
  // field keeps focus across the write.
  const [shown, setShown] = useState({
    storedStart,
    storedDuration,
    syncToken,
  });
  if (
    shown.storedStart !== storedStart ||
    shown.storedDuration !== storedDuration ||
    shown.syncToken !== syncToken
  ) {
    setShown({ storedStart, storedDuration, syncToken });
    setStart(storedStart);
    setDuration(storedDuration);
  }

  const reset = () => {
    setStart(storedStart);
    setDuration(storedDuration);
  };

  // Commits on blur or Enter only: a time field changes value with every
  // typed segment, and each commit stores the whole draft. Only the field
  // being left commits, so leaving an unchanged field never resends a
  // change that failed in the other one.
  const commit = (control: "start" | "duration") => {
    const changed =
      control === "start" ? start !== storedStart : duration !== storedDuration;
    if (!changed) return;
    // An unchanged start keeps its minute, which may fall on the next day.
    const startMinute =
      start === storedStart ? stop.startMinute : timeToMinute(start, window);
    const durationMin = Number(duration);
    if (startMinute === null || !Number.isInteger(durationMin)) {
      reset();
      return;
    }
    const outcome = onCommitTimes(
      position,
      { startMinute, durationMin },
      control,
    );
    if (outcome === "refused") reset();
  };

  const commitOnEnter =
    (control: "start" | "duration") =>
    (event: KeyboardEvent<HTMLInputElement>) => {
      if (event.key !== "Enter") return;
      event.preventDefault();
      commit(control);
    };

  return (
    <div className="grid grid-cols-1 items-start gap-3 min-[420px]:grid-cols-2">
      <div className="grid gap-1.5">
        <label htmlFor={`${id}-start`} className="text-sm font-semibold">
          {copy.startTime}
        </label>
        <input
          id={`${id}-start`}
          type="time"
          data-focus-key={stopFocusKey(position, "start")}
          value={start}
          disabled={disabled}
          onChange={(event) => setStart(event.target.value)}
          onBlur={() => commit("start")}
          onKeyDown={commitOnEnter("start")}
          className={`${inputBaseClasses} min-w-0`}
        />
      </div>
      <div className="grid gap-1.5">
        <label htmlFor={`${id}-duration`} className="text-sm font-semibold">
          {copy.duration}
        </label>
        <input
          id={`${id}-duration`}
          type="number"
          inputMode="numeric"
          min={1}
          max={1440}
          data-focus-key={stopFocusKey(position, "duration")}
          value={duration}
          disabled={disabled}
          onChange={(event) => setDuration(event.target.value)}
          onBlur={() => commit("duration")}
          onKeyDown={commitOnEnter("duration")}
          className={`${inputBaseClasses} min-w-0`}
        />
      </div>
    </div>
  );
}
