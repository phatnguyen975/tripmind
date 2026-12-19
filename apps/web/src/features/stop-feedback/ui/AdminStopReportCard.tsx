import { useId } from "react";
import { Link } from "react-router";
import { formatDateTime, useLocale } from "@/shared/i18n";
import { StatusChip } from "@/shared/ui";
import type { AdminStopReport } from "../api/adminStopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";

export function AdminStopReportCard({ report }: { report: AdminStopReport }) {
  const { locale } = useLocale();
  const reporterId = useId();
  const copy = stopFeedbackMessages[locale];
  const { place } = report.stop;
  const placeName =
    locale === "en" ? (place.nameEn ?? place.nameVi) : place.nameVi;

  return (
    // Focusable so that "Show more" can hand focus to the first new report.
    <li
      tabIndex={-1}
      className="min-w-0 space-y-2 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-4"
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
        <StatusChip label={copy.modes[report.mode]} />
        {report.originatingRunId !== null && (
          <StatusChip tone="success" label={copy.admin.agentRunBadge} />
        )}
      </div>
      <h2 className="font-semibold">
        <Link
          to={`/admin/stop-reports/${encodeURIComponent(report.reportId)}`}
          // Two reports can name one place, so the reporter tells them apart.
          aria-describedby={reporterId}
          className="inline-flex min-h-11 max-w-full min-w-11 items-center [overflow-wrap:anywhere] text-[var(--route)] underline underline-offset-4"
        >
          {placeName}
        </Link>
      </h2>
      <p className="text-sm break-words">
        {report.group?.name ?? copy.individualSchedule}
      </p>
      <p id={reporterId} className="text-sm break-words text-[var(--muted)]">
        {report.reporter.displayName} ·{" "}
        {formatDateTime(report.reportedAt, locale)}
      </p>
    </li>
  );
}
