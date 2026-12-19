import { useInfiniteQuery } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { usePageHeading } from "@/shared/ui";
import {
  adminStopReportsQueryKeys,
  listAdminStopReports,
} from "../api/adminStopReportsApi";
import { planningMode, reportReason } from "../api/stopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";
import { adminAccess } from "../model/adminAccess";
import { describeStopReportProblem } from "../model/stopReportProblem";
import { useAdminGate } from "../model/useAdminGate";
import { AdminAccessState } from "../ui/AdminAccessState";
import { AdminStopReportCard } from "../ui/AdminStopReportCard";
import {
  AdminStopReportFilters,
  type AdminFilters,
} from "../ui/AdminStopReportFilters";
import { ReportResults } from "../ui/ReportResults";

/** The filters a URL names. A reason or mode not offered is left out. */
function readFilters(params: URLSearchParams): AdminFilters {
  return {
    reason: reportReason.safeParse(params.get("reason")).data ?? "",
    mode: planningMode.safeParse(params.get("mode")).data ?? "",
    scheduleId: params.get("scheduleId") ?? "",
    runId: params.get("runId") ?? "",
  };
}

export interface AdminStopReportsPageProps {
  client: HttpClient;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
  /** The viewer's session ended while the app was open. */
  sessionEnded: boolean;
  /** The list found that the session has ended. */
  onSessionExpired: () => void;
}

/** The administrator queue of every stop report. */
export function AdminStopReportsPage({
  client,
  status,
  account,
  sessionEnded,
  onSessionExpired,
}: AdminStopReportsPageProps) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const [params, setParams] = useSearchParams();
  const filters = readFilters(params);

  const reports = useInfiniteQuery({
    queryKey: adminStopReportsQueryKeys.list(account?.id ?? "", filters),
    initialPageParam: null as string | null,
    queryFn: ({ signal, pageParam }) =>
      listAdminStopReports(client, {
        locale,
        signal,
        ...filters,
        cursor: pageParam,
      }),
    getNextPageParam: (page) => page.nextCursor,
    enabled: adminAccess(status, account?.role, null) === "granted",
    retry: false,
    gcTime: 0,
  });
  const kind = reports.error
    ? describeStopReportProblem(reports.error).kind
    : null;
  const heading = usePageHeading(copy.admin.queueTitle, status !== "restoring");
  const access = useAdminGate({
    status,
    role: account?.role,
    problem: kind,
    hasData: Boolean(reports.data),
    sessionEnded,
    onSessionExpired,
    heading,
  });

  if (access === "restoring") return <p role="status">{copy.loading}</p>;
  if (access !== "granted") {
    return <AdminAccessState access={access} heading={heading} />;
  }

  const apply = (next: AdminFilters) => {
    const query = new URLSearchParams(
      Object.entries(next).filter(([, value]) => value !== ""),
    );
    if (query.toString() !== params.toString()) setParams(query);
  };

  return (
    <section className="mx-auto w-full max-w-3xl space-y-6">
      <header className="space-y-2">
        <h1
          ref={heading}
          tabIndex={-1}
          className="text-3xl font-bold break-words"
        >
          {copy.admin.queueTitle}
        </h1>
        <p>{copy.admin.queueIntro}</p>
      </header>
      <AdminStopReportFilters filters={filters} onChange={apply} />
      <ReportResults
        key={JSON.stringify(filters)}
        reports={reports}
        renderReport={(report) => <AdminStopReportCard report={report} />}
        filtered={Object.values(filters).some((value) => value !== "")}
        onClearFilters={() => {
          apply({ reason: "", mode: "", scheduleId: "", runId: "" });
          // The button leaves with the filters.
          heading.current?.focus();
        }}
      />
    </section>
  );
}
