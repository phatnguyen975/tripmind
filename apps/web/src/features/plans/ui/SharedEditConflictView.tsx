import { useState } from "react";
import { Button } from "@/shared/ui";
import type { Schedule } from "../api/scheduleSchemas";
import type { plansMessages } from "../locales/messages";
import type { SharedScheduleProposal } from "../model/sharedScheduleEdits";

type PlansMessages = (typeof plansMessages)["vi"];

function formatTime(minute: number): string {
  const clamped = ((minute % 1440) + 1440) % 1440;
  const h = String(Math.floor(clamped / 60)).padStart(2, "0");
  const m = String(clamped % 60).padStart(2, "0");
  return `${h}:${m}`;
}

export interface SharedEditConflictViewProps {
  copy: PlansMessages;
  latestSchedule: Schedule;
  attemptedProposal: SharedScheduleProposal;
  isReapplying: boolean;
  headingRef: React.RefObject<HTMLHeadingElement | null>;
  onStartFromLatest: () => void;
}

export function SharedEditConflictView({
  copy,
  latestSchedule,
  attemptedProposal,
  isReapplying,
  headingRef,
  onStartFromLatest,
}: SharedEditConflictViewProps) {
  const days = latestSchedule.days.map((d) => d.date);
  const [selectedDay, setSelectedDay] = useState(() => days[0] ?? "");
  const activeDay = days.includes(selectedDay) ? selectedDay : (days[0] ?? "");

  const latestStops =
    latestSchedule.itinerary.find((d) => d.date === activeDay)?.stops ?? [];
  const attemptedStops =
    attemptedProposal.itinerary.find((d) => d.date === activeDay)?.stops ?? [];

  return (
    <section
      aria-label={copy.sharedEditConflictHeading}
      className="space-y-4 rounded-[var(--radius-surface)] border border-[var(--danger)]/40 bg-[var(--surface)] p-5"
    >
      <div className="space-y-1">
        <h2
          ref={headingRef}
          tabIndex={-1}
          className="text-xl font-bold text-[var(--danger)]"
        >
          {copy.sharedEditConflictHeading}
        </h2>
        <p className="text-sm text-[var(--muted)]">
          {copy.sharedEditConflictBody}
        </p>
      </div>

      {days.length > 0 && (
        <div
          role="tablist"
          aria-label={copy.sharedEditMoveDayTitle}
          className="flex flex-wrap gap-2"
        >
          {days.map((date) => (
            <Button
              key={date}
              type="button"
              role="tab"
              aria-selected={date === activeDay}
              variant={date === activeDay ? "primary" : "secondary"}
              onClick={() => setSelectedDay(date)}
            >
              {date}
            </Button>
          ))}
        </div>
      )}

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <div className="space-y-2 rounded-[var(--radius-control)] border border-[var(--line)]/40 p-4">
          <h3 className="font-semibold">{copy.sharedEditConflictLatest}</h3>
          <ul className="space-y-2 text-sm">
            {latestStops.map((stop) => (
              <li
                key={stop.stopId}
                className="rounded-[var(--radius-control)] bg-[var(--soft)] p-2"
              >
                <p className="font-medium">{stop.place.nameVi}</p>
                <p className="text-[var(--muted)]">
                  {formatTime(stop.startMinute)} – {formatTime(stop.endMinute)}
                </p>
              </li>
            ))}
          </ul>
        </div>

        <div className="space-y-2 rounded-[var(--radius-control)] border border-[var(--line)]/40 p-4">
          <h3 className="font-semibold">{copy.sharedEditConflictAttempted}</h3>
          <ul className="space-y-2 text-sm">
            {attemptedStops.map((stop) => (
              <li
                key={stop.stopId}
                className="rounded-[var(--radius-control)] bg-[var(--soft)] p-2"
              >
                <p className="font-medium">{stop.place.nameVi}</p>
                <p className="text-[var(--muted)]">
                  {formatTime(stop.startMinute)} – {formatTime(stop.endMinute)}
                </p>
              </li>
            ))}
          </ul>
        </div>
      </div>

      {!isReapplying ? (
        <Button type="button" onClick={onStartFromLatest}>
          {copy.sharedEditConflictStartFromLatest}
        </Button>
      ) : (
        <p className="text-sm font-medium text-[var(--muted)]">
          {copy.sharedEditConflictKeepComparing}
        </p>
      )}
    </section>
  );
}
