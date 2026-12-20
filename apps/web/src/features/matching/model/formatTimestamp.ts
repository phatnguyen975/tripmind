import type { SupportedLocale } from "@/shared/i18n";

export const MATCHING_TIME_ZONE = "Asia/Ho_Chi_Minh";

export function formatMatchingTimestamp(
  iso: string,
  locale: SupportedLocale,
): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-US", {
    timeZone: MATCHING_TIME_ZONE,
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date);
}
