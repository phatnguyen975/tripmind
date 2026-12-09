import type { SupportedLocale } from "@/shared/i18n";
import { plansMessages } from "../locales/messages";

/** A trip date as its weekday and day, such as "Thứ Bảy 12/12". */
export function dayHeading(date: string, locale: SupportedLocale): string {
  const tag = locale === "vi" ? "vi-VN" : "en-GB";
  const instant = new Date(`${date}T00:00:00Z`);
  const weekday = new Intl.DateTimeFormat(tag, {
    weekday: "long",
    timeZone: "UTC",
  }).format(instant);
  const day = new Intl.DateTimeFormat(tag, {
    day: "numeric",
    month: "numeric",
    timeZone: "UTC",
  }).format(instant);
  return plansMessages[locale].dayHeading
    .replace("{weekday}", weekday)
    .replace("{date}", day);
}
