import type { ReactNode } from "react";
import { formatVnd, useLocale } from "@/shared/i18n";
import { StatusChip } from "@/shared/ui";
import type { Schedule, ScheduleWarning } from "../api/scheduleSchemas";
import { startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import { formatLocalDate } from "../model/formatLocalDate";
import { formatMinute } from "../model/stopTime";

/** The starting point and one route timeline for each date that has stops. */
export function ScheduleItinerary({
  schedule,
  renderStopExtra,
}: {
  schedule: Schedule;
  /** Adds what another feature shows on a stop card. */
  renderStopExtra?: (stop: { stopId: string; placeName: string }) => ReactNode;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const people = new Map(
    schedule.participants.map((person) => [
      person.participantId,
      person.displayName,
    ]),
  );
  const warningsOf = (stopId: string): ScheduleWarning[] =>
    schedule.warnings.filter((warning) => warning.stopId === stopId);

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-bold">{copy.scheduleItinerary}</h2>
      <p className="text-[var(--muted)]">
        {copy.scheduleOrigin}:{" "}
        {startingPlaceName(schedule.startingPlace, locale)}
      </p>
      {schedule.itinerary.map((day) => {
        const number =
          schedule.days.findIndex((item) => item.date === day.date) + 1;
        const label = copy.dayLabel
          .replace("{n}", String(number))
          .replace("{date}", formatLocalDate(day.date, locale));
        return (
          <section
            key={day.date}
            className="space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-5"
          >
            <h3 className="text-lg font-bold">{label}</h3>
            <ol aria-label={label} className="space-y-4">
              {day.stops.map((stop) => (
                <li
                  key={stop.stopId}
                  className="min-w-0 space-y-1 border-s-4 border-[var(--route)] ps-3"
                >
                  <p className="font-semibold">
                    {formatMinute(stop.startMinute, locale)}–
                    {formatMinute(stop.endMinute, locale)}
                  </p>
                  <p className="flex flex-wrap items-center gap-2">
                    <strong className="break-words">
                      {startingPlaceName(stop.place, locale)}
                    </strong>
                    <StatusChip
                      label={
                        stop.place.indoorOutdoor === "indoor"
                          ? copy.scheduleIndoor
                          : copy.scheduleOutdoor
                      }
                    />
                  </p>
                  {renderStopExtra?.({
                    stopId: stop.stopId,
                    placeName: startingPlaceName(stop.place, locale),
                  })}
                  {stop.selections.map((selection) => (
                    <p
                      key={selection.participantId}
                      className="text-sm text-[var(--muted)]"
                    >
                      {copy.scheduleSelectionsOf
                        .replace(
                          "{name}",
                          people.get(selection.participantId) ?? "",
                        )
                        .replace(
                          "{items}",
                          selection.options
                            .map((option) =>
                              option.priceVnd === null
                                ? option.name
                                : `${option.name} (${formatVnd(option.priceVnd, locale)})`,
                            )
                            .join(", "),
                        )}
                    </p>
                  ))}
                  <ul className="space-y-1">
                    {warningsOf(stop.stopId).map((warning, index) => (
                      <li
                        key={index}
                        className="rounded-[var(--radius-control)] border border-[var(--pending)] bg-[var(--pending-surface)] px-2 py-1 text-sm text-[var(--pending)]"
                      >
                        {warning.message}
                      </li>
                    ))}
                  </ul>
                </li>
              ))}
            </ol>
          </section>
        );
      })}
    </div>
  );
}
