import type { Page } from "@playwright/test";

export interface MockStopReport {
  reason: string;
  revision: number;
  stop: { stopId: string };
}

const listPath = /^\/schedules\/[^/]+\/stop-reports$/;

/**
 * Serves a schedule's stop reports, filtered as the query asks, `pageSize` at
 * a time: the cursor is the index of the next report.
 */
export async function mockStopReports(
  page: Page,
  reports: MockStopReport[] = [],
  pageSize = 20,
) {
  await page.route(
    (url) => url.port === "8080" && listPath.test(url.pathname),
    (route) => {
      const query = new URL(route.request().url()).searchParams;
      const matching = reports.filter(
        (report) =>
          [null, report.reason].includes(query.get("reason")) &&
          [null, report.stop.stopId].includes(query.get("stopId")) &&
          [null, String(report.revision)].includes(query.get("revision")),
      );
      const start = Number(query.get("cursor") ?? 0);
      const end = start + pageSize;
      return route.fulfill({
        json: {
          items: matching.slice(start, end),
          nextCursor: end < matching.length ? String(end) : null,
        },
      });
    },
  );
}
