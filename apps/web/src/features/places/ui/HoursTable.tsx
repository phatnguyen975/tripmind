import { useId } from "react";
import type { SupportedLocale } from "@/shared/i18n";
import type { PlaceMessages } from "../locales/messages";
import { weeklyHoursRows } from "../model/placeDetailsPresentation";
import type { PlaceDetails } from "../model/placeSchema";

export interface HoursTableProps {
  weeklyHours: PlaceDetails["weeklyHours"];
  note: string | null;
  messages: PlaceMessages;
  locale: SupportedLocale;
}

/**
 * Weekly opening hours: one row per weekday in two columns at every width. A
 * break is a gap between periods, so it needs no row of its own.
 */
export function HoursTable({
  weeklyHours,
  note,
  messages,
  locale,
}: HoursTableProps) {
  const headingId = useId();
  const rows = weeklyHoursRows(weeklyHours, locale);
  const hasBreak = rows.some((row) => row.periods.length > 1);

  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <h2 id={headingId} className="text-xl font-bold">
        {messages.hours}
      </h2>
      <table className="w-full border-collapse text-start">
        <tbody>
          {rows.map((row) => (
            <tr
              key={row.weekday}
              aria-current={row.isToday ? "date" : undefined}
              className={`border-b border-[var(--line)]/40 ${row.isToday ? "bg-[var(--soft)] font-semibold" : ""}`}
            >
              <th
                scope="row"
                className="py-2 ps-3 pe-3 text-start font-semibold [overflow-wrap:anywhere]"
              >
                {row.dayLabel}
              </th>
              <td className="py-2 pe-3 [overflow-wrap:anywhere]">
                <span className={row.closed ? "text-[var(--muted)]" : ""}>
                  {row.text}
                </span>
                {row.isToday ? (
                  <span className="ms-1.5 text-sm text-[var(--route)]">
                    ({messages.today})
                  </span>
                ) : null}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {hasBreak ? (
        <p className="text-sm text-[var(--muted)]">{messages.breakNote}</p>
      ) : null}
      {note ? (
        <p lang="vi" className="text-sm">
          {note}
        </p>
      ) : null}
    </section>
  );
}
