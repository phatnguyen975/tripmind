import { useId } from "react";
import type { SupportedLocale } from "@/shared/i18n";
import { StatusChip } from "@/shared/ui";
import type { PlaceMessages } from "../locales/messages";
import {
  listedPriceText,
  presentPricedOption,
} from "../model/placeDetailsPresentation";
import type { PlaceDetails } from "../model/placeSchema";

export interface PricesSectionProps {
  listedVisitPriceVnd: number;
  options: PlaceDetails["pricedOptions"];
  messages: PlaceMessages;
  locale: SupportedLocale;
}

/** The listed visit price and every priced option of the response. */
export function PricesSection({
  listedVisitPriceVnd,
  options,
  messages,
  locale,
}: PricesSectionProps) {
  const headingId = useId();
  const optionsHeadingId = useId();

  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <h2 id={headingId} className="text-xl font-bold">
        {messages.prices}
      </h2>
      <dl className="flex flex-wrap gap-x-3">
        <dt className="font-semibold">{messages.listedPrice}</dt>
        <dd>{listedPriceText(listedVisitPriceVnd, locale)}</dd>
      </dl>
      <h3 id={optionsHeadingId} className="text-lg font-bold">
        {messages.options}
      </h3>
      {options.length > 0 ? (
        <ul aria-labelledby={optionsHeadingId} className="space-y-2">
          {options.map((option) => {
            const view = presentPricedOption(option, locale);
            return (
              <li
                key={view.id}
                className="grid gap-x-4 gap-y-1 rounded-[var(--radius-control)] border border-[var(--line)]/40 p-3 min-[520px]:grid-cols-[minmax(0,1fr)_6.5rem_7.5rem_11rem] min-[520px]:items-center"
              >
                <span className="font-semibold">{view.name}</span>
                <span className="text-[var(--muted)]">{view.kindLabel}</span>
                <strong className="tabular-nums min-[520px]:text-end">
                  {view.priceText}
                </strong>
                <div className="min-[520px]:text-end">
                  {view.unavailableForPlanning ? (
                    <StatusChip tone="pending" label={view.relationText} />
                  ) : (
                    <span className="text-sm text-[var(--muted)]">
                      {view.relationText}
                    </span>
                  )}
                </div>
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="text-[var(--muted)]">{messages.noOptions}</p>
      )}
    </section>
  );
}
