import type { SupportedLocale } from "@/shared/i18n";
import { plansMessages } from "../locales/messages";

const MINUTES_PER_DAY = 1440;

interface DailyWindow {
  opensAtMinute: number;
  closesAtMinute: number;
}

/**
 * Shows a minute from local midnight of the trip date as `HH:MM`, the value
 * of a time field. Minutes from 1440 fall on the next local date.
 */
export function clockTime(minute: number): string {
  const inDay = minute % MINUTES_PER_DAY;
  const hours = String(Math.floor(inDay / 60)).padStart(2, "0");
  return `${hours}:${String(inDay % 60).padStart(2, "0")}`;
}

/** Shows a minute as a Ho Chi Minh City time, marking the next day. */
export function formatMinute(minute: number, locale: SupportedLocale): string {
  const time = clockTime(minute);
  return minute >= MINUTES_PER_DAY
    ? `${time} ${plansMessages[locale].plusDay}`
    : time;
}

/**
 * Reads a time field value as a minute of the trip date. In a window that
 * ends the next day, a time before the opening belongs to the next day when
 * it still fits before the closing. A date without a window, such as one
 * that left the trip, keeps the time on that date.
 */
export function timeToMinute(
  value: string,
  window: DailyWindow | null,
): number | null {
  const match = /^(\d{2}):(\d{2})$/.exec(value);
  if (!match) return null;
  const hours = Number(match[1]);
  const minutes = Number(match[2]);
  if (hours > 23 || minutes > 59) return null;
  const minute = hours * 60 + minutes;
  if (
    window !== null &&
    window.closesAtMinute > MINUTES_PER_DAY &&
    minute < window.opensAtMinute &&
    minute + MINUTES_PER_DAY <= window.closesAtMinute
  ) {
    return minute + MINUTES_PER_DAY;
  }
  return minute;
}
