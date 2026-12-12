import { useId, type ReactNode, type Ref } from "react";
import { useLocale } from "@/shared/i18n";
import { Panel } from "@/shared/ui";
import type { AgentProposal, AgentSelection } from "../api/agentRunSchemas";
import { startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";

/**
 * The places the saved selection pins and removes, then what can be done with
 * it. The region takes focus when a link jumps to it.
 */
export function SelectionSummary({
  ref,
  id,
  selection,
  candidates,
  children,
}: {
  ref: Ref<HTMLElement>;
  id: string;
  selection: AgentSelection;
  candidates: AgentProposal["candidates"];
  children: ReactNode;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const titleId = useId();
  const pinnedId = useId();
  const removedId = useId();
  const groups = [
    [pinnedId, copy.selectionPinnedList, selection.pinnedPlaceIds],
    [removedId, copy.selectionRemovedList, selection.removedPlaceIds],
  ] as const;

  return (
    <section ref={ref} id={id} tabIndex={-1} aria-labelledby={titleId}>
      <Panel className="space-y-3 break-words">
        <h2 id={titleId} className="text-xl font-bold">
          {copy.selectionTitle}
        </h2>
        {groups.map(([labelId, label, ids]) => {
          const chosen = candidates.filter(({ place }) =>
            ids.includes(place.placeId),
          );
          return (
            <div key={labelId}>
              <p id={labelId} className="font-bold">
                {label.replace("{count}", String(chosen.length))}
              </p>
              {chosen.length > 0 && (
                <ul aria-labelledby={labelId}>
                  {chosen.map(({ place }) => (
                    <li key={place.placeId}>
                      {startingPlaceName(place, locale)}
                    </li>
                  ))}
                </ul>
              )}
            </div>
          );
        })}
        {children}
      </Panel>
    </section>
  );
}
