import { useId } from "react";
import type { SupportedLocale } from "@/shared/i18n";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import {
  formatCheckedDate,
  sourceHostname,
  sourceTopicLabels,
} from "../model/placeDetailsPresentation";
import type { PlaceDetails } from "../model/placeSchema";

export interface SourcesSectionProps {
  sources: PlaceDetails["sources"];
  checkedOn: string;
  release: string;
  messages: PlaceMessages;
  locale: SupportedLocale;
}

/** Where the checked facts come from, with the check date and release. */
export function SourcesSection({
  sources,
  checkedOn,
  release,
  messages,
  locale,
}: SourcesSectionProps) {
  const headingId = useId();
  const [before, after] = messages.checkedOn.split("{date}");

  return (
    <section aria-labelledby={headingId} className="space-y-3">
      <h2 id={headingId} className="text-xl font-bold">
        {messages.sources}
      </h2>
      <ul className="space-y-1">
        {sources.map((source) => {
          const topics = sourceTopicLabels(source.covers, locale).join(", ");
          return (
            <li key={source.url} className="flex flex-wrap gap-x-3">
              <a
                href={source.url}
                rel="noopener noreferrer"
                className="[overflow-wrap:anywhere]"
              >
                {sourceHostname(source.url)}
              </a>
              {topics ? (
                <span className="text-[var(--muted)]">{topics}</span>
              ) : null}
            </li>
          );
        })}
      </ul>
      <p className="flex flex-wrap gap-x-3 text-[var(--muted)]">
        <span>
          {before}
          <time dateTime={checkedOn}>
            {formatCheckedDate(checkedOn, locale)}
          </time>
          {after}
        </span>
        <span>{formatMessage(messages.releaseLabel, { release })}</span>
      </p>
    </section>
  );
}
