import { useId } from "react";
import { useLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";
import type { AgentProposal } from "../api/agentRunSchemas";
import { startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import { dayHeading } from "../model/dayHeading";

type Frame = AgentProposal["dayFrame"];

/** The frame's entries by trip date, keeping the proposal's order. */
function byDate(dayFrame: Frame) {
  const days = new Map<string, Frame>();
  for (const entry of dayFrame) {
    days.set(entry.date, [...(days.get(entry.date) ?? []), entry]);
  }
  return [...days];
}

/** Suggested places by date and time of day. It reserves no visit times. */
export function DayOutline({
  dayFrame,
  candidates,
  removedPlaceIds,
}: {
  dayFrame: Frame;
  candidates: AgentProposal["candidates"];
  /** Places the creator removed, which stay listed as excluded. */
  removedPlaceIds: string[];
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const titleId = useId();
  const names = new Map(
    candidates.map(({ place }) => {
      const name = startingPlaceName(place, locale);
      return [
        place.placeId,
        removedPlaceIds.includes(place.placeId)
          ? copy.selectionExcluded.replace("{place}", name)
          : name,
      ];
    }),
  );

  return (
    <section aria-labelledby={titleId}>
      <Panel className="space-y-3 break-words">
        <h2 id={titleId} className="text-xl font-bold">
          {copy.proposalOutlineTitle}
        </h2>
        <p className="text-[var(--muted)]">{copy.proposalOutlineHint}</p>
        {byDate(dayFrame).map(([date, entries]) => (
          <div key={date} className="space-y-2">
            <h3 className="font-bold">{dayHeading(date, locale)}</h3>
            <ul className="space-y-2">
              {entries.map((entry) => (
                <li key={entry.period}>
                  <strong className="block">
                    {copy[`proposal.period.${entry.period}`]}
                  </strong>
                  <span>
                    {entry.placeIds
                      .flatMap((id) => names.get(id) ?? [])
                      .join(" · ")}
                  </span>
                </li>
              ))}
            </ul>
          </div>
        ))}
      </Panel>
    </section>
  );
}
