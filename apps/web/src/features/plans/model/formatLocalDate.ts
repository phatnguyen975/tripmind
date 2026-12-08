import type { SupportedLocale } from "@/shared/i18n";

/** Shows a calendar date such as `2026-12-12` in the active locale. */
export function formatLocalDate(date: string, locale: SupportedLocale): string {
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-US", {
    dateStyle: "medium",
    timeZone: "UTC",
  }).format(new Date(`${date}T00:00:00Z`));
}
