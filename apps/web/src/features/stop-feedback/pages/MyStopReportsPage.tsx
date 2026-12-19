import { useInfiniteQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Panel, usePageHeading } from "@/shared/ui";
import type { ReportReason } from "../api/stopReportSchemas";
import { listMyStopReports, stopReportsQueryKeys } from "../api/stopReportsApi";
import { stopFeedbackMessages } from "../locales/messages";
import { listReportReasons } from "../model/reportReasons";
import { describeStopReportProblem } from "../model/stopReportProblem";
import { ReportFilter } from "../ui/ReportFilter";
import { ReportResults } from "../ui/ReportResults";
import { StopReportCard } from "../ui/StopReportCard";

// A select option cannot have an empty value, so "no filter" has its own.
const ALL = "all";

export interface MyStopReportsPageProps {
  client: HttpClient;
  account: SessionAccount | null;
  /** The list found that the session has ended. */
  onSessionExpired: () => void;
}

/** The member's reports on every schedule they can still read. */
export function MyStopReportsPage({
  client,
  account,
  onSessionExpired,
}: MyStopReportsPageProps) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const heading = usePageHeading(copy.myReportsTitle);
  const [reason, setReason] = useState<ReportReason | typeof ALL>(ALL);
  const reasonFilter = reason === ALL ? null : reason;
  const member = account?.role === "member";

  const reports = useInfiniteQuery({
    queryKey: stopReportsQueryKeys.mine(account?.id ?? "", reasonFilter),
    initialPageParam: null as string | null,
    queryFn: ({ signal, pageParam }) =>
      listMyStopReports(client, {
        locale,
        signal,
        reason: reasonFilter,
        cursor: pageParam,
      }),
    getNextPageParam: (page) => page.nextCursor,
    enabled: member,
    retry: false,
    gcTime: 0,
  });
  const kind = reports.error
    ? describeStopReportProblem(reports.error).kind
    : null;

  useEffect(() => {
    if (kind === "unauthenticated") onSessionExpired();
  }, [kind, onSessionExpired]);

  return (
    <section className="mx-auto w-full max-w-3xl space-y-6">
      <h1
        ref={heading}
        tabIndex={-1}
        className="text-3xl font-bold break-words"
      >
        {copy.myReportsTitle}
      </h1>
      {!member || kind === "accessDenied" ? (
        <Panel className="space-y-3">
          <h2 className="text-xl font-bold">{copy.accessDeniedTitle}</h2>
          <p>{copy.accessDeniedBody}</p>
        </Panel>
      ) : (
        <>
          <p>{copy.myReportsIntro}</p>
          <div className="flex flex-wrap gap-3">
            <ReportFilter
              label={copy.filterReason}
              value={reason}
              options={[
                { value: ALL, label: copy.filterAll },
                ...listReportReasons(locale).map((option) => ({
                  value: option.reason,
                  label: option.label,
                })),
              ]}
              onValueChange={setReason}
            />
          </div>
          <ReportResults
            key={reason}
            reports={reports}
            renderReport={(report) => (
              <StopReportCard report={report} ownList />
            )}
            filtered={reasonFilter !== null}
            onClearFilters={() => {
              setReason(ALL);
              // The button leaves with the filter.
              heading.current?.focus();
            }}
          />
        </>
      )}
    </section>
  );
}
