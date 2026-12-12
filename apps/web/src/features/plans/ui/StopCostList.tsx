import { formatVnd, useLocale } from "@/shared/i18n";
import { plansMessages } from "../locales/messages";
import type { StopCost } from "../model/evaluationReview";

/** What each traveler spends at one stop, as the evaluation returned it. */
export function StopCostList({
  place,
  costs,
}: {
  place: string;
  costs: StopCost[];
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  return (
    <div className="space-y-1">
      <h4 className="text-sm font-semibold">{copy.stopCosts}</h4>
      <ul
        aria-label={copy.stopCostsName.replace("{place}", place)}
        className="space-y-1 text-sm"
      >
        {costs.map((cost) => (
          <li key={cost.participantId} className="flex flex-wrap gap-x-3">
            <span className="break-words">{cost.name}</span>
            <span className="font-semibold">
              {cost.amountVnd === null
                ? copy.costUnknown
                : formatVnd(cost.amountVnd, locale)}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}
