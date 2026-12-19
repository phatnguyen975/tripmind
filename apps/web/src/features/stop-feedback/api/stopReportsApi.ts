import type { z } from "zod";
import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import {
  stopReportPage,
  travelerStopReport,
  type ReportReason,
  type StopReportPage,
  type TravelerStopReport,
} from "./stopReportSchemas";

export interface StopReportSubmission {
  /** The schedule's current revision, as the member sees it. */
  revision: number;
  stopId: string;
  reason: ReportReason;
}

interface ListOptions {
  locale: SupportedLocale;
  signal: AbortSignal;
  reason?: ReportReason | "" | null;
  limit?: number | null;
  cursor?: string | null;
}

export type ListScheduleStopReportsOptions = ListOptions & {
  stopId?: string | null;
  revision?: number | null;
};

// A report reads the same in every language, so no key names the locale: the
// labels come from the messages, and a switch reads nothing again.
export const stopReportsQueryKeys = {
  schedule: (accountId: string, scheduleId: string) =>
    ["stop-reports", accountId, scheduleId] as const,
  mine: (accountId: string, reason: ReportReason | null) =>
    ["stop-reports", accountId, "mine", reason] as const,
  own: (accountId: string, scheduleId: string, revision: number) =>
    ["stop-reports", accountId, scheduleId, "own", revision] as const,
  list: (
    accountId: string,
    scheduleId: string,
    reason: ReportReason | null,
    stopId: string | null,
  ) => ["stop-reports", accountId, scheduleId, "list", reason, stopId] as const,
};

const scheduleReportsPath = (scheduleId: string) =>
  `/schedules/${encodeURIComponent(scheduleId)}/stop-reports`;

export async function createStopReport(
  client: HttpClient,
  scheduleId: string,
  { revision, stopId, reason }: StopReportSubmission,
  { locale }: { locale: SupportedLocale },
): Promise<TravelerStopReport> {
  return travelerStopReport.parse(
    await client.request<unknown>(scheduleReportsPath(scheduleId), {
      method: "POST",
      auth: true,
      headers: { "Accept-Language": locale },
      body: { revision, stopId, reason },
    }),
  );
}

/**
 * Sends only the parameters that have a value: the server rejects an empty
 * one as a malformed query.
 */
export async function readPage<Page>(
  client: HttpClient,
  path: string,
  parameters: Record<string, string | number | null | undefined>,
  { locale, signal }: Pick<ListOptions, "locale" | "signal">,
  schema: z.ZodType<Page>,
): Promise<Page> {
  const query = new URLSearchParams();
  for (const [name, value] of Object.entries(parameters)) {
    if (value !== null && value !== undefined && value !== "") {
      query.set(name, String(value));
    }
  }
  return schema.parse(
    await client.request<unknown>(query.size ? `${path}?${query}` : path, {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

export function listScheduleStopReports(
  client: HttpClient,
  scheduleId: string,
  {
    reason,
    stopId,
    revision,
    limit,
    cursor,
    ...request
  }: ListScheduleStopReportsOptions,
): Promise<StopReportPage> {
  return readPage(
    client,
    scheduleReportsPath(scheduleId),
    { reason, stopId, revision, limit, cursor },
    request,
    stopReportPage,
  );
}

export function listMyStopReports(
  client: HttpClient,
  { reason, limit, cursor, ...request }: ListOptions,
): Promise<StopReportPage> {
  return readPage(
    client,
    "/stop-reports",
    { reason, limit, cursor },
    request,
    stopReportPage,
  );
}
