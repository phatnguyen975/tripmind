import { useQuery } from "@tanstack/react-query";
import { useId } from "react";
import { Link, useLocation } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, Panel, usePageHeading } from "@/shared/ui";
import type { AdminStopReportDetail } from "../api/adminStopReportSchemas";
import {
  adminStopReportsQueryKeys,
  getAdminStopReport,
} from "../api/adminStopReportsApi";
import { stopFeedbackMessages } from "../locales/messages";
import { adminAccess } from "../model/adminAccess";
import { describeStopReportProblem } from "../model/stopReportProblem";
import { useAdminGate } from "../model/useAdminGate";
import { AdminAccessState } from "../ui/AdminAccessState";
import { usePlaceName } from "../model/usePlaceName";
import { AdminStopReportSummary } from "../ui/AdminStopReportCard";
import { RunEvidence } from "../ui/RunEvidence";

export interface AdminStopReportDetailPageProps {
  client: HttpClient;
  reportId: string;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
  /** The viewer's session ended while the app was open. */
  sessionEnded: boolean;
  /** The read found that the session has ended. */
  onSessionExpired: () => void;
}

/** One report and the evidence of the agent run behind its schedule. */
export function AdminStopReportDetailPage({
  client,
  reportId,
  status,
  account,
  sessionEnded,
  onSessionExpired,
}: AdminStopReportDetailPageProps) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];

  const report = useQuery({
    queryKey: adminStopReportsQueryKeys.detail(account?.id ?? "", reportId),
    queryFn: ({ signal }) =>
      getAdminStopReport(client, reportId, { locale, signal }),
    enabled: adminAccess(status, account?.role, null) === "granted",
    retry: false,
    gcTime: 0,
  });
  const kind = report.error
    ? describeStopReportProblem(report.error).kind
    : null;
  const heading = usePageHeading(
    copy.admin.detailTitle,
    status !== "restoring",
  );
  const access = useAdminGate({
    status,
    role: account?.role,
    problem: kind,
    hasData: Boolean(report.data),
    sessionEnded,
    onSessionExpired,
    heading,
  });

  if (access === "restoring") return <p role="status">{copy.loading}</p>;
  if (access !== "granted") {
    return <AdminAccessState access={access} heading={heading} />;
  }

  return (
    <section className="mx-auto w-full max-w-3xl space-y-6">
      <BackToQueue />
      <header className="space-y-2">
        <h1
          ref={heading}
          tabIndex={-1}
          className="text-3xl font-bold break-words"
        >
          {copy.admin.detailTitle}
        </h1>
        <p className="font-mono text-sm [overflow-wrap:anywhere] text-[var(--muted)]">
          {reportId}
        </p>
      </header>
      {kind === "reportNotFound" ? (
        <FeedbackBanner
          tone="error"
          title={copy.notFoundTitle}
          message={copy.notFoundBody}
        />
      ) : report.data ? (
        <Report report={report.data} />
      ) : report.isError ? (
        <FeedbackBanner
          tone="error"
          message={copy.loadError}
          action={
            <Button onClick={() => void report.refetch()}>
              {copy.tryAgain}
            </Button>
          }
        />
      ) : (
        <p role="status">{copy.loading}</p>
      )}
    </section>
  );
}

/** Returns to the queue with the filters the report was opened from. */
function BackToQueue() {
  const { locale } = useLocale();
  const state = useLocation().state as { queueSearch?: unknown } | null;
  const search = state?.queueSearch;

  return (
    <Link
      to={`/admin/stop-reports${typeof search === "string" ? search : ""}`}
      className="inline-flex min-h-11 min-w-11 items-center gap-1 font-semibold text-[var(--route)] underline underline-offset-4"
    >
      <span aria-hidden="true">←</span>
      {stopFeedbackMessages[locale].admin.backToList}
    </Link>
  );
}

function Report({ report }: { report: AdminStopReportDetail }) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const placeId = useId();
  const placeName = usePlaceName(report);

  return (
    <>
      <Panel role="region" aria-labelledby={placeId} className="space-y-2">
        <AdminStopReportSummary
          report={report}
          title={<span id={placeId}>{placeName}</span>}
        />
      </Panel>
      {report.runEvidence ? (
        <RunEvidence evidence={report.runEvidence} />
      ) : (
        <Panel>
          <p className="[overflow-wrap:anywhere]">{copy.admin.manualNotice}</p>
        </Panel>
      )}
    </>
  );
}
