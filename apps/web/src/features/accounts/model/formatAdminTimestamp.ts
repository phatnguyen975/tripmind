import type { SupportedLocale } from "@/shared/i18n";

const hoChiMinhPartsFormatter = new Intl.DateTimeFormat("en-GB", {
  timeZone: "Asia/Ho_Chi_Minh",
  year: "numeric",
  month: "2-digit",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
  hour12: false,
});

/**
 * Formats an ISO timestamp in Asia/Ho_Chi_Minh time:
 * - `vi`: `dd/mm/yyyy hh:mm:ss`
 * - `en`: `yyyy-mm-dd hh:mm:ss`
 */
export function formatAdminTimestamp(
  iso: string | null | undefined,
  locale: SupportedLocale,
): string {
  if (!iso) return "—";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "—";

  const parts = hoChiMinhPartsFormatter.formatToParts(date);
  const get = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((part) => part.type === type)?.value ?? "00";

  const day = get("day");
  const month = get("month");
  const year = get("year");
  const hour = get("hour");
  const minute = get("minute");
  const second = get("second");

  if (locale === "vi") {
    return `${day}/${month}/${year} ${hour}:${minute}:${second}`;
  }
  return `${year}-${month}-${day} ${hour}:${minute}:${second}`;
}
