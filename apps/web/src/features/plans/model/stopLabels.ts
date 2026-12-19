import { formatVisitTime, type SupportedLocale } from "@/shared/i18n";
import { startingPlaceName } from "../api/plansApi";
import type { Schedule } from "../api/scheduleSchemas";

/**
 * Names each stop by its place, keyed by stop in itinerary order. Stops that
 * share a name also say when they start, so that they can be told apart.
 */
export function labelStops(
  itinerary: Schedule["itinerary"],
  locale: SupportedLocale,
): Map<string, string> {
  const stops = itinerary.flatMap((day) =>
    day.stops.map((stop) => ({
      ...stop,
      date: day.date,
      name: startingPlaceName(stop.place, locale),
    })),
  );
  const uses = new Map<string, number>();
  for (const { name } of stops) uses.set(name, (uses.get(name) ?? 0) + 1);
  return new Map(
    stops.map(({ stopId, name, date, startMinute }) => [
      stopId,
      uses.get(name) === 1
        ? name
        : `${name} (${formatVisitTime(date, startMinute, locale)})`,
    ]),
  );
}
