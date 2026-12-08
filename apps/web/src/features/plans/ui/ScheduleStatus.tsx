import { useId } from "react";
import { formatVnd, useLocale } from "@/shared/i18n";
import type { BudgetStatus, Schedule } from "../api/scheduleSchemas";
import { plansMessages } from "../locales/messages";

/**
 * The current status of a group schedule against the group's limits, as
 * text. It never shows a personal cap, the applicable cap's value, the
 * amount over it or who set it: the response carries none of them.
 */
export function ScheduleStatus({
  status,
  participants,
}: {
  status: BudgetStatus;
  participants: Schedule["participants"];
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const headingId = useId();
  const over = status.state === "overBudget";
  const names = participants
    .filter((person) =>
      status.participantsOverCap.includes(person.participantId),
    )
    .map((person) => person.displayName);
  return (
    <section
      aria-labelledby={headingId}
      className={`space-y-2 rounded-[var(--radius-surface)] border-s-4 border-y border-e p-5 ${
        over
          ? "border-[var(--error)] bg-[var(--error-surface)]"
          : "border-[var(--success)] bg-[var(--success-surface)]"
      }`}
    >
      <h2 id={headingId} className="text-xl font-bold">
        {over ? copy.savedOverBudget : copy.savedWithinLimits}
      </h2>
      <p>
        {copy.scheduleCurrentGroupBudget.replace(
          "{amount}",
          formatVnd(status.currentGroupBudgetVnd, locale),
        )}
      </p>
      {status.exceededLimits.includes("groupBudget") && (
        <p>{copy.scheduleOverBudgetGroup}</p>
      )}
      {status.exceededLimits.includes("applicableCap") && names.length > 0 && (
        <p>{copy.scheduleOverBudgetCap.replace("{names}", names.join(", "))}</p>
      )}
    </section>
  );
}
