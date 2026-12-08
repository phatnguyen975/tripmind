import type { SupportedLocale } from "@/shared/i18n";
import { plansMessages } from "../locales/messages";

const MINUTES_PER_DAY = 1440;

/**
 * Shows a minute counted from local midnight of the trip date as a 24-hour
 * time. A minute on the next local date carries the "(+1 day)" mark.
 */
export function formatMinute(minute: number, locale: SupportedLocale): string {
  const inDay = minute % MINUTES_PER_DAY;
  const clock = `${String(Math.floor(inDay / 60)).padStart(2, "0")}:${String(
    inDay % 60,
  ).padStart(2, "0")}`;
  return minute >= MINUTES_PER_DAY
    ? `${clock} ${plansMessages[locale].plusDay}`
    : clock;
}
