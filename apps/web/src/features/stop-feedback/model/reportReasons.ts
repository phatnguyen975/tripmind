import type { SupportedLocale } from "@/shared/i18n";
import { reportReason, type ReportReason } from "../api/stopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";

export interface ReportReasonOption {
  reason: ReportReason;
  label: string;
  description: string;
}

/** The supported reasons, in the order every screen offers them. */
export function listReportReasons(
  locale: SupportedLocale,
): ReportReasonOption[] {
  const { reasons } = stopFeedbackMessages[locale];
  return reportReason.options.map((reason) => ({
    reason,
    ...reasons[reason],
  }));
}
