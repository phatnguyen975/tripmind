import { CalendarDays, Users, Wallet } from "lucide-react";
import { formatVnd, useLocale } from "@/shared/i18n";
import type { TripInputs } from "../api/planningSchemas";
import { plansMessages } from "../locales/messages";
import { describeTrip } from "../model/tripLabels";

/** A group of this size or smaller is named; a larger one is counted. */
const NAMED_TRAVELERS = 3;

/** The dates, travelers and budget a proposal was asked for. */
export function TripBrief({
  inputs,
  budgetVnd,
}: {
  inputs: TripInputs;
  /** Null when no amount can be read. */
  budgetVnd: number | null;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const { scope, group, days, participants } = inputs;
  const { dates } = describeTrip(
    {
      scope,
      group,
      startDate: days[0]!.date,
      endDate: days[days.length - 1]!.date,
    },
    locale,
  );
  const travelers =
    scope === "individual"
      ? copy.individual
      : participants.length > NAMED_TRAVELERS
        ? copy.tripBriefTravelers.replace(
            "{count}",
            String(participants.length),
          )
        : participants.map(({ displayName }) => displayName).join(", ");
  const budget =
    budgetVnd === null
      ? null
      : (scope === "group"
          ? copy.budgetGroupLive
          : copy.budgetIndividual
        ).replace("{amount}", formatVnd(budgetVnd, locale));
  const facts = [
    { Icon: CalendarDays, text: dates },
    { Icon: Users, text: travelers },
    ...(budget === null ? [] : [{ Icon: Wallet, text: budget }]),
  ];

  return (
    <ul
      aria-label={copy.tripDetails}
      className="flex flex-wrap gap-x-4 gap-y-1 border-y border-[var(--line)] py-2.5 text-[var(--muted)]"
    >
      {facts.map(({ Icon, text }) => (
        <li key={text} className="flex min-w-0 items-center gap-1.5">
          <Icon size={16} aria-hidden="true" className="shrink-0" />
          <span className="min-w-0 break-words">{text}</span>
        </li>
      ))}
    </ul>
  );
}
