import { useId } from "react";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";
import type { DraftStop, TripWindow } from "../api/planningSchemas";
import { plansMessages } from "../locales/messages";
import { clockTime, formatMinute } from "../model/stopTime";
import { StopCard, type TimeCommit } from "./StopCard";

function dayHeading(date: string, locale: SupportedLocale): string {
  const tag = locale === "vi" ? "vi-VN" : "en-GB";
  const instant = new Date(`${date}T00:00:00Z`);
  const weekday = new Intl.DateTimeFormat(tag, {
    weekday: "long",
    timeZone: "UTC",
  }).format(instant);
  const day = new Intl.DateTimeFormat(tag, {
    day: "numeric",
    month: "numeric",
    timeZone: "UTC",
  }).format(instant);
  return plansMessages[locale].dayHeading
    .replace("{weekday}", weekday)
    .replace("{date}", day);
}

interface Props {
  date: string;
  /** The date's window, or null when the date is no longer in the trip. */
  window: TripWindow | null;
  stops: DraftStop[];
  /** The number of the date's first stop across the whole trip. */
  firstNumber: number;
  disabled: boolean;
  syncToken: string;
  onCommitTimes: TimeCommit;
}

/** One trip date with its stops; a date no longer in the trip is dashed. */
export function DayCard({
  date,
  window,
  stops,
  firstNumber,
  disabled,
  syncToken,
  onCommitTimes,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const headingId = useId();
  const outside = window === null;
  return (
    <section aria-labelledby={headingId}>
      <Panel
        className={`space-y-4 ${outside ? "border-2 border-dashed border-[var(--line)]" : ""}`}
      >
        <div className="flex flex-wrap items-baseline justify-between gap-2">
          <h2 id={headingId} className="text-xl font-bold">
            {dayHeading(date, locale)}
          </h2>
          {window && (
            <span className="text-[var(--muted)]">
              {copy.window
                .replace("{from}", clockTime(window.opensAtMinute))
                .replace("{to}", formatMinute(window.closesAtMinute, locale))}
            </span>
          )}
        </div>
        {outside && (
          <p className="font-medium text-[var(--error)]">{copy.outsideTrip}</p>
        )}
        {stops.length > 0 ? (
          <ol className="space-y-3">
            {stops.map((stop, index) => (
              <StopCard
                key={stop.stopId}
                stop={stop}
                position={{ date, index }}
                number={firstNumber + index}
                window={window}
                disabled={disabled}
                syncToken={syncToken}
                onCommitTimes={onCommitTimes}
              />
            ))}
          </ol>
        ) : (
          <p className="text-[var(--muted)]">{copy.noStops}</p>
        )}
      </Panel>
    </section>
  );
}
