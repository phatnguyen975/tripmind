import type { ReactNode } from "react";
import { formatVnd, useLocale } from "@/shared/i18n";
import { StatusChip } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import type { EvaluationReview } from "../model/evaluationReview";

/** Each person's estimate with its flags, and the total against the budget. */
export function ReviewFigures({
  review,
  personAction,
}: {
  review: EvaluationReview;
  /** A control beside one person's estimate, where the page has a target. */
  personAction?: (participantId: string) => ReactNode;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const { total } = review;
  return (
    <>
      <div className="space-y-2">
        <h3 className="font-bold">{copy.reviewPerPerson}</h3>
        <ul className="space-y-2">
          {review.people.map((person) => (
            <li
              key={person.participantId}
              className="flex flex-wrap items-center gap-x-3 gap-y-1"
            >
              <span className="font-semibold">{person.name}</span>
              <span>{formatVnd(person.amountVnd, locale)}</span>
              {person.incomplete && (
                <StatusChip tone="pending" label={copy.reviewIncomplete} />
              )}
              {person.overCap && (
                <StatusChip tone="error" label={copy.reviewOverCap} />
              )}
              {personAction?.(person.participantId)}
            </li>
          ))}
        </ul>
      </div>
      {total && (
        <div className="space-y-2">
          <h3 className="font-bold">{copy.reviewTotal}</h3>
          <p className="font-semibold">
            {copy.reviewOfBudget
              .replace("{total}", formatVnd(total.amountVnd, locale))
              .replace("{budget}", formatVnd(total.budgetVnd, locale))}
          </p>
          <progress
            aria-label={copy.reviewMeterLabel}
            value={total.meterValue}
            max={Math.max(total.budgetVnd, 1)}
            className="h-3 w-full accent-[var(--route)]"
          />
          {total.overBudget && (
            <p className="font-medium text-[var(--error)]">
              {copy.reviewOverBudget}
            </p>
          )}
        </div>
      )}
    </>
  );
}
