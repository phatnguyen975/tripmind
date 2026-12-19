import { useId } from "react";
import { Link } from "react-router";
import { formatDateTime, formatVisitTime, useLocale } from "@/shared/i18n";
import { StatusChip } from "@/shared/ui";
import type { TravelerStopReport } from "../api/stopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";

export function StopReportCard({
  report,
  ownList = false,
}: {
  report: TravelerStopReport;
  /** In the member's own list, where the card names its schedule. */
  ownList?: boolean;
}) {
  const { locale } = useLocale();
  const placeId = useId();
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
        {!ownList && report.isOwnReport && (
          <StatusChip label={copy.ownReport} />
        )}
      </div>
      <p id={placeId} className="font-semibold break-words">
        {placeName}
      </p>
      <p className="text-sm break-words">
        {copy.visit.replace(
          "{time}",
          formatVisitTime(report.stop.dayDate, report.stop.startMinute, locale),
        )}
        {" · "}
        {copy.modes[report.mode]}
      </p>
      {ownList && (
        <p className="text-sm break-words">
          {report.group?.name ?? copy.individualSchedule}
        </p>
      )}
      <p className="text-sm break-words text-[var(--muted)]">
        {!ownList && <>{report.reporter.displayName} · </>}
        {formatDateTime(report.reportedAt, locale)}
      </p>
      {ownList && (
        <Link
          to={`/schedules/${encodeURIComponent(report.scheduleId)}`}
          aria-describedby={placeId}
          className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
        >
          {copy.viewSchedule}
        </Link>
      )}
    </li>
  );
}
