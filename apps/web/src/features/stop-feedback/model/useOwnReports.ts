import { useQuery } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import type {
  StopReportPage,
  TravelerStopReport,
} from "../api/stopReportSchemas";
import {
  listScheduleStopReports,
  stopReportsQueryKeys,
} from "../api/stopReportsApi";

export interface OwnReportsInput {
  client: HttpClient;
  accountId: string;
  scheduleId: string;
  /** The schedule's current revision. */
  revision: number;
}

/**
 * The member's own reports on the current revision, from every page. The
 * listed reports are filtered and paginated, so they cannot answer this.
 */
export function useOwnReports({
  client,
  accountId,
  scheduleId,
  revision,
}: OwnReportsInput) {
  const { locale } = useLocale();
  return useQuery({
    queryKey: stopReportsQueryKeys.own(accountId, scheduleId, revision),
    queryFn: async ({ signal }) => {
      const own: TravelerStopReport[] = [];
      let cursor: string | null = null;
      do {
        const page: StopReportPage = await listScheduleStopReports(
          client,
          scheduleId,
          { locale, signal, revision, limit: 50, cursor },
        );
        own.push(
          ...page.items.filter(
            (report) => report.isOwnReport && report.revision === revision,
          ),
        );
        cursor = page.nextCursor;
      } while (cursor !== null);
      return own;
    },
    retry: false,
    gcTime: 0,
  });
}
