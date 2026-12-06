import type { SupportedLocale } from "@/shared/i18n";

export function formatVnd(amount: number, locale: SupportedLocale): string {
  return new Intl.NumberFormat(locale === "vi" ? "vi-VN" : "en-US", {
    style: "currency",
    currency: "VND",
    maximumFractionDigits: 0,
  }).format(amount);
}
