import type { SupportedLocale } from "@/shared/i18n";
import { plansMessages } from "../locales/messages";
import { formatLocalDate } from "./formatLocalDate";

interface TripSummary {
  scope: "individual" | "group";
  group: { name: string } | null;
  startDate: string;
  endDate: string;
}

/** The scope and the dates of a draft or a saved schedule, as shown on its card. */
export function describeTrip(trip: TripSummary, locale: SupportedLocale) {
  const copy = plansMessages[locale];
  const scope =
    trip.scope === "group" && trip.group
      ? copy.groupScope.replace("{name}", trip.group.name)
      : copy.individual;
  const start = formatLocalDate(trip.startDate, locale);
  const dates =
    trip.startDate === trip.endDate
      ? start
      : copy.dates
          .replace("{start}", start)
          .replace("{end}", formatLocalDate(trip.endDate, locale));
  return { scope, dates };
}
