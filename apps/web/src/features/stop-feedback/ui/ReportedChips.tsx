import { useLocale } from "@/shared/i18n";
import { StatusChip } from "@/shared/ui";
import { stopFeedbackMessages } from "../locales/messages";
import { useOwnReports, type OwnReportsInput } from "../model/useOwnReports";

/** The reasons the member already reported on one stop at this revision. */
export function ReportedChips({
  stopId,
  ...input
}: OwnReportsInput & { stopId: string }) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const own = useOwnReports(input);
  const reports = (own.data ?? []).filter(
    (report) => report.stop.stopId === stopId,
  );
  if (reports.length === 0) return null;

  return (
    <p className="flex flex-wrap gap-2">
      {reports.map((report) => (
        <StatusChip
          key={report.reportId}
          tone="pending"
          label={copy.reportedReason.replace(
            "{reason}",
            copy.reasons[report.reason].label,
          )}
        />
      ))}
    </p>
  );
}
