import { WEEKDAYS, type Weekday } from "./discoveryQuery";

const PLANNING_TIME_ZONE = "Asia/Ho_Chi_Minh";

const formatter = new Intl.DateTimeFormat("en-US", {
  timeZone: PLANNING_TIME_ZONE,
  weekday: "short",
  hour: "2-digit",
  minute: "2-digit",
  hourCycle: "h23",
});

const WEEKDAY_BY_SHORT_NAME: Record<string, Weekday> = {
  Mon: "mon",
  Tue: "tue",
  Wed: "wed",
  Thu: "thu",
  Fri: "fri",
  Sat: "sat",
  Sun: "sun",
};

/**
 * The weekday code and `HH:MM` time in Ho Chi Minh City, independent of the
 * browser's time zone.
 */
export function getOpenNow(now: Date = new Date()): {
  weekday: Weekday;
  time: string;
} {
  const parts = Object.fromEntries(
    formatter.formatToParts(now).map((part) => [part.type, part.value]),
  );
  const weekday = WEEKDAY_BY_SHORT_NAME[parts.weekday] ?? WEEKDAYS[0];
  return { weekday, time: `${parts.hour}:${parts.minute}` };
}
