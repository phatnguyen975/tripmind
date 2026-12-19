import { useLocale } from "@/shared/i18n";
import type { AdminStopReport } from "../api/adminStopReportSchemas";

/** The place as the report recorded it, in the active language. */
export function usePlaceName(report: AdminStopReport): string {
  const { locale } = useLocale();
  const { place } = report.stop;
  return locale === "en" ? (place.nameEn ?? place.nameVi) : place.nameVi;
}
