import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import {
  adminStopReportDetail,
  adminStopReportPage,
  type AdminStopReportDetail,
  type AdminStopReportPage,
} from "./adminStopReportSchemas";
import type { PlanningMode, ReportReason } from "./stopReportSchemas";
import { readPage } from "./stopReportsApi";

export const adminStopReportsQueryKeys = {
  list: (accountId: string, filters: object) =>
    ["stop-reports", accountId, "admin", filters] as const,
  detail: (accountId: string, reportId: string) =>
    ["stop-reports", accountId, "admin", "detail", reportId] as const,
};

interface ReadOptions {
  locale: SupportedLocale;
  signal: AbortSignal;
}

export type ListAdminStopReportsOptions = ReadOptions & {
  reason?: ReportReason | "" | null;
  mode?: PlanningMode | "" | null;
  /** Sent as typed: the server judges whether an identifier is well formed. */
  scheduleId?: string | null;
  runId?: string | null;
  limit?: number | null;
  cursor?: string | null;
};

export function listAdminStopReports(
  client: HttpClient,
  {
    reason,
    mode,
    scheduleId,
    runId,
    limit,
    cursor,
    ...request
  }: ListAdminStopReportsOptions,
): Promise<AdminStopReportPage> {
  return readPage(
    client,
    "/admin/stop-reports",
    { reason, mode, scheduleId, runId, limit, cursor },
    request,
    adminStopReportPage,
  );
}

export async function getAdminStopReport(
  client: HttpClient,
  reportId: string,
  { locale, signal }: ReadOptions,
): Promise<AdminStopReportDetail> {
  return adminStopReportDetail.parse(
    await client.request<unknown>(
      `/admin/stop-reports/${encodeURIComponent(reportId)}`,
      { auth: true, headers: { "Accept-Language": locale }, signal },
    ),
  );
}
