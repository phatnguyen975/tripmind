import type { SupportedLocale } from "@/shared/i18n";

const HCM_TIME_ZONE = "Asia/Ho_Chi_Minh";

export function formatHcmDateTime(
  iso: string,
  locale: SupportedLocale,
): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    timeZone: HCM_TIME_ZONE,
    dateStyle: "medium",
    timeStyle: "short",
  }).format(date);
}

export function formatHcmDate(iso: string, locale: SupportedLocale): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    timeZone: HCM_TIME_ZONE,
    dateStyle: "medium",
  }).format(date);
}

export function formatHcmTime(iso: string, locale: SupportedLocale): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    timeZone: HCM_TIME_ZONE,
    timeStyle: "short",
  }).format(date);
}
