import type { SupportedLocale } from "@/shared/i18n";

/** Shows an instant in Ho Chi Minh City time in the active locale. */
export function formatDateTime(iso: string, locale: SupportedLocale): string {
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-US", {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: "Asia/Ho_Chi_Minh",
  }).format(new Date(iso));
}
