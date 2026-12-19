import type { Page } from "@playwright/test";

export interface MockStopReport {
  reason: string;
  revision: number;
  stop: { stopId: string };
}

export interface MockSubmission {
  revision: number;
  stopId: string;
  reason: string;
}

/** The status and body that answer one submitted report. */
export type MockAnswer = (body: MockSubmission) => {
  status: number;
  json: object;
};

const listPath = /^\/schedules\/[^/]+\/stop-reports$/;

/**
 * Serves a schedule's stop reports, filtered as the query asks, `pageSize` at
 * a time: the cursor is the index of the next report. A submitted report is
 * recorded unless `refuse` answers it. Returns what was submitted.
 */
export async function mockStopReports(
  page: Page,
  reports: MockStopReport[] = [],
  pageSize = 20,
  refuse?: MockAnswer,
) {
  const stored = [...reports];
  const submitted: MockSubmission[] = [];
  await page.route(
    (url) => url.port === "8080" && listPath.test(url.pathname),
    (route) => {
      if (route.request().method() === "POST") {
        const body = route.request().postDataJSON() as MockSubmission;
        submitted.push(body);
        if (refuse) return route.fulfill(refuse(body));
        const created = {
          ...stored[0]!,
          reportId: `8e1c4a90-2d3f-4b7a-9c5e-9${String(submitted.length).padStart(11, "0")}`,
          revision: body.revision,
          reason: body.reason,
          stop: { ...stored[0]!.stop, stopId: body.stopId },
          isOwnReport: true,
        };
        stored.unshift(created);
        return route.fulfill({ status: 201, json: created });
      }
      const query = new URL(route.request().url()).searchParams;
      const matching = stored.filter(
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
  return submitted;
}
