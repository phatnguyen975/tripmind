import { formatDateTime } from "./formatDateTime";
import type { SupportedLocale } from "./locale";

/**
 * Shows when a visit starts, from its trip date and its minute from local
 * midnight. A minute from 1440 shows on the next date.
 */
export function formatVisitTime(
  date: string,
  minute: number,
  locale: SupportedLocale,
): string {
  // Ho Chi Minh City keeps one offset all year.
  const midnight = Date.parse(`${date}T00:00:00+07:00`);
  return formatDateTime(
    new Date(midnight + minute * 60_000).toISOString(),
    locale,
  );
}
