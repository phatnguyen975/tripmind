import { useId } from "react";
import { formatVnd, useLocale } from "@/shared/i18n";
import type { BudgetStatus, Schedule } from "../api/scheduleSchemas";
import { plansMessages } from "../locales/messages";

/** Each participant's accepted estimate, the total, the budget at Save and the release. */
export function ScheduleSpending({
  schedule,
  status,
}: {
  schedule: Schedule;
  /** Marks each participant whose estimate exceeds the applicable cap. */
  status: BudgetStatus | null;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const headingId = useId();
  return (
    <section
      aria-labelledby={headingId}
      className="space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-5"
    >
      <h2 id={headingId} className="text-xl font-bold">
        {copy.scheduleSpending}
      </h2>
      <ul className="space-y-2">
        {schedule.participants.map((person) => (
          <li
            key={person.participantId}
            className="flex flex-wrap justify-between gap-2"
          >
            <span className="break-words">{person.displayName}</span>
            <span className="font-semibold">
              {formatVnd(person.estimateVnd, locale)}
            </span>
            {status?.participantsOverCap.includes(person.participantId) && (
              <span className="basis-full text-sm font-semibold text-[var(--error)]">
                {copy.scheduleOverCapFlag}
              </span>
            )}
          </li>
        ))}
      </ul>
      <p className="flex flex-wrap justify-between gap-2 border-t border-[var(--line)] pt-3 font-bold">
        <span>{copy.scheduleTotal}</span>
        <span>{formatVnd(schedule.totalVnd, locale)}</span>
      </p>
      <p className="text-sm text-[var(--muted)]">
        {copy.scheduleBudgetAtSave.replace(
          "{amount}",
          formatVnd(schedule.budgetAtAcceptanceVnd, locale),
        )}{" "}
        · {copy.scheduleRelease.replace("{version}", schedule.release.version)}
      </p>
    </section>
  );
}
