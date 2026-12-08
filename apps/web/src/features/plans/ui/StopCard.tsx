import { useId, useState, type KeyboardEvent } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, inputBaseClasses, StatusChip } from "@/shared/ui";
import type { DraftStop, TripWindow } from "../api/planningSchemas";
import { startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import type { StopPosition } from "../model/draftEdits";
import { stopFocusKey } from "../model/focusKeys";
import { clockTime, formatMinute, timeToMinute } from "../model/stopTime";

export type CommitOutcome = "accepted" | "ignored" | "refused";

export type TimeCommit = (
  position: StopPosition,
  times: { startMinute: number; durationMin: number },
  control: "start" | "duration",
) => CommitOutcome;

interface Props {
  stop: DraftStop;
  position: StopPosition;
  /** The stop's number across the whole trip. */
  number: number;
  /** The date's window, or null for a date no longer in the trip. */
  window: TripWindow | null;
  disabled: boolean;
  /** Changes when the fields must show the stored times again. */
  syncToken: string;
  onCommitTimes: TimeCommit;
  onReplace: (position: StopPosition) => void;
  onRemove: (position: StopPosition) => void;
}

export function StopCard({
  stop,
  position,
  number,
  window,
  disabled,
  syncToken,
  onCommitTimes,
  onReplace,
  onRemove,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const name = startingPlaceName(stop.place, locale);
  return (
    <li
      data-stop-id={stop.stopId}
      className="flex gap-3 rounded-[var(--radius-control)] border border-[var(--line)] p-3 sm:p-4"
    >
      <span
        aria-hidden="true"
        className="flex size-8 shrink-0 items-center justify-center rounded-full bg-[var(--soft)] font-bold"
      >
        {number}
      </span>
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
          onCommitTimes={onCommitTimes}
        />
        <p>
          {copy.endsAt.replace("{time}", formatMinute(stop.endMinute, locale))}
        </p>
        <div className="flex flex-wrap gap-2">
          <Button
            data-focus-key={stopFocusKey(position, "replace")}
            disabled={disabled}
            onClick={() => onReplace(position)}
          >
            {copy.replace}
          </Button>
          <Button
            variant="destructive"
            aria-label={copy.removeName.replace("{place}", name)}
            data-focus-key={stopFocusKey(position, "remove")}
            disabled={disabled}
            onClick={() => onRemove(position)}
          >
            {copy.remove}
          </Button>
        </div>
        {/* FEAT-004-T09 lists this stop's violations and warnings here. */}
        <div data-stop-problems={stop.stopId} />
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
}: Omit<Props, "number" | "onReplace" | "onRemove">) {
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
