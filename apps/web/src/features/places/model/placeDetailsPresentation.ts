import type { SupportedLocale } from "@/shared/i18n";
import { getPlaceMessages } from "../locales/messages";
import { WEEKDAYS, type Weekday } from "./discoveryQuery";
import { getOpenNow } from "./openNow";
import type {
  OpeningPeriod,
  PlaceDetails,
  PlaceLocation,
  PricedOption,
} from "./placeSchema";

const MINUTES_PER_DAY = 1440;
const NON_BREAKING_SPACE = " ";

function toMinutes(time: string): number {
  const [hours, minutes] = time.split(":").map(Number);
  return hours * 60 + minutes;
}

/** `HH:MM` on a 24-hour clock; a time past 24:00 wraps into the next morning. */
function clockTime(minutes: number): string {
  const wrapped = minutes % MINUTES_PER_DAY;
  const hours = Math.floor(wrapped / 60);
  return `${String(hours).padStart(2, "0")}:${String(wrapped % 60).padStart(2, "0")}`;
}

/**
 * One opening period as `HH:MM–HH:MM`. A closing time after 24:00 is shown as
 * the next morning's time with a localized "next day" label.
 */
export function formatPeriod(
  period: OpeningPeriod,
  locale: SupportedLocale,
): string {
  const closes = toMinutes(period.closes);
  const text = `${clockTime(toMinutes(period.opens))}–${clockTime(closes)}`;
  return closes > MINUTES_PER_DAY
    ? `${text} (${getPlaceMessages(locale).nextDay})`
    : text;
}

export interface WeeklyHoursRow {
  weekday: Weekday;
  dayLabel: string;
  closed: boolean;
  /** Each opening period on its own, so a break stays visible. */
  periods: string[];
  /** The periods joined for display, or the localized "Closed". */
  text: string;
  /** Whether this is today's weekday in Ho Chi Minh City. */
  isToday: boolean;
}

/** Monday to Sunday, every day present. An empty day is closed all day. */
export function weeklyHoursRows(
  weeklyHours: PlaceDetails["weeklyHours"],
  locale: SupportedLocale,
  now: Date = new Date(),
): WeeklyHoursRow[] {
  const messages = getPlaceMessages(locale);
  const today = getOpenNow(now).weekday;
  return WEEKDAYS.map((weekday) => {
    const periods = weeklyHours[weekday].map((period) =>
      formatPeriod(period, locale),
    );
    const closed = periods.length === 0;
    return {
      weekday,
      dayLabel: messages.days[weekday],
      closed,
      periods,
      text: closed ? messages.closed : periods.join(", "),
      isToday: weekday === today,
    };
  });
}

/** Whole VND: `60.000 ₫` in Vietnamese, `₫60,000` in English. */
export function formatVnd(amount: number, locale: SupportedLocale): string {
  const separator = locale === "vi" ? "." : ",";
  const grouped = String(Math.trunc(amount)).replace(
    /\B(?=(\d{3})+(?!\d))/g,
    separator,
  );
  return locale === "vi" ? `${grouped}${NON_BREAKING_SPACE}₫` : `₫${grouped}`;
}

/** A listed price or option price; zero is shown as "Free". */
export function listedPriceText(
  amount: number,
  locale: SupportedLocale,
): string {
  return amount === 0
    ? getPlaceMessages(locale).free
    : formatVnd(amount, locale);
}

export interface PricedOptionView {
  id: string;
  name: string;
  kindLabel: string;
  priceText: string;
  relationText: string;
  /** True for an unresolved option, which planning cannot use. */
  unavailableForPlanning: boolean;
}

export function presentPricedOption(
  option: PricedOption,
  locale: SupportedLocale,
): PricedOptionView {
  const messages = getPlaceMessages(locale);
  return {
    id: option.id,
    name: option.name,
    kindLabel: messages.optionKinds[option.kind],
    priceText: listedPriceText(option.priceVnd, locale),
    relationText: messages.visitChargeRelations[option.visitChargeRelation],
    unavailableForPlanning: option.visitChargeRelation === "unresolved",
  };
}

/** Labels for the topics a source covers. Unknown topics are omitted. */
export function sourceTopicLabels(
  covers: readonly string[],
  locale: SupportedLocale,
): string[] {
  const labels: Record<string, string> = getPlaceMessages(locale).sourceTopics;
  return covers.flatMap((topic) =>
    Object.hasOwn(labels, topic) ? [labels[topic]] : [],
  );
}

/** A street-precision location is a nearby street, not the place itself. */
export function isApproximateLocation(
  location: Pick<PlaceLocation, "precision">,
): boolean {
  return location.precision === "street";
}

const LOCALE_TAGS: Record<SupportedLocale, string> = {
  vi: "vi-VN",
  en: "en-US",
};

/** A `YYYY-MM-DD` check date as a long date, independent of the browser's zone. */
export function formatCheckedDate(
  isoDate: string,
  locale: SupportedLocale,
): string {
  return new Intl.DateTimeFormat(LOCALE_TAGS[locale], {
    dateStyle: "long",
    timeZone: "UTC",
  }).format(new Date(`${isoDate}T00:00:00Z`));
}

/** The host of a source link, without a leading `www.`. */
export function sourceHostname(url: string): string {
  return new URL(url).hostname.replace(/^www\./, "");
}
