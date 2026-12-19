import { formatDateTime, useLocale } from "@/shared/i18n";
import { StatusChip } from "@/shared/ui";
import type { TravelerStopReport } from "../api/stopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";

export function StopReportCard({ report }: { report: TravelerStopReport }) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const { place } = report.stop;
  const placeName =
    locale === "en" ? (place.nameEn ?? place.nameVi) : place.nameVi;

  return (
    // Focusable so that "Show more" can hand focus to the first new report.
    <li
      tabIndex={-1}
      className="min-w-0 space-y-2 rounded-[var(--radius-control)] border border-[var(--line)] p-4"
    >
      <div className="flex flex-wrap gap-2">
        <StatusChip tone="error" label={copy.reasons[report.reason].label} />
        <StatusChip
          tone={report.isCurrentRevision ? "success" : "pending"}
          label={(report.isCurrentRevision
            ? copy.currentRevision
            : copy.priorRevision
          ).replace("{revision}", String(report.revision))}
        />
        {report.isOwnReport && <StatusChip label={copy.ownReport} />}
      </div>
      <p className="font-semibold break-words">{placeName}</p>
      <p className="text-sm break-words text-[var(--muted)]">
        {report.reporter.displayName} ·{" "}
        {formatDateTime(report.reportedAt, locale)}
      </p>
    </li>
  );
}
