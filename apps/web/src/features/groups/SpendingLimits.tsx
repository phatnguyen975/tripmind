import { useId, type ReactNode } from "react";
import { useLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";
import { formatVnd } from "./formatVnd";
import { groupMessages } from "./messages";

export interface GroupLimits {
  groupBudgetVnd: number | null;
  myCapVnd: number | null;
  effectiveCapVnd: number | null;
}

export function SpendingLimits({
  limits,
  budgetAction,
  capAction,
}: {
  limits: GroupLimits;
  budgetAction?: ReactNode;
  capAction?: ReactNode;
}) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const headingId = useId();
  const amount = (value: number | null, empty: string) =>
    value === null ? empty : formatVnd(value, locale);
  return (
    <Panel role="region" aria-labelledby={headingId}>
      <h2 id={headingId} className="text-xl font-bold">
        {copy.limitsTitle}
      </h2>
      <dl className="mt-4 space-y-4">
        <div>
          <dt className="text-sm font-semibold text-[var(--muted)]">
            {copy.groupBudget}
          </dt>
          <dd className="break-words text-lg font-bold">
            {amount(limits.groupBudgetVnd, copy.budgetNotSet)}
          </dd>
          {budgetAction && <dd className="mt-2">{budgetAction}</dd>}
        </div>
        <div>
          <dt className="text-sm font-semibold text-[var(--muted)]">
            {copy.myCap}
          </dt>
          <dd className="break-words text-lg font-bold">
            {amount(limits.myCapVnd, copy.capNotSet)}
          </dd>
          {capAction && <dd className="mt-2">{capAction}</dd>}
        </div>
        <div>
          <dt className="text-sm font-semibold text-[var(--muted)]">
            {copy.effectiveCap}
          </dt>
          <dd className="break-words text-lg font-bold">
            {amount(limits.effectiveCapVnd, copy.effectiveNone)}
          </dd>
          <dd className="mt-1 text-sm text-[var(--muted)]">
            {copy.effectiveNote}
          </dd>
        </div>
      </dl>
    </Panel>
  );
}
