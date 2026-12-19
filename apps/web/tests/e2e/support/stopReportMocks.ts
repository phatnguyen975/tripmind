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

/**
 * Serves the member's own reports like `mockStopReports`. While `failing` is
 * set, every read answers 500.
 */
export async function mockMyStopReports(
  page: Page,
  reports: MockStopReport[] = [],
  pageSize = 20,
) {
  const server = { failing: false };
  await page.route(
    // The page itself has the same path on the dev server's port.
    (url) => url.port === "8080" && url.pathname === "/stop-reports",
    (route) => {
      if (server.failing) {
        return route.fulfill({
          status: 500,
          contentType: "application/problem+json",
          json: {
            type: "urn:tripmind:problem:internal-error",
            title: "Internal error",
            status: 500,
            detail: "Try again.",
          },
        });
      }
      const query = new URL(route.request().url()).searchParams;
      const matching = reports.filter((report) =>
        [null, report.reason].includes(query.get("reason")),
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
  return server;
}

export interface MockAdminStopReport {
  reason: string;
  mode: string;
  scheduleId: string;
  originatingRunId: string | null;
}

const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Serves every report to an administrator, filtered and paginated like
 * `mockStopReports`. An identifier that is not a UUID answers 400, and while
 * `failing` is set every read answers 500.
 */
export async function mockAdminStopReports(
  page: Page,
  reports: MockAdminStopReport[] = [],
  pageSize = 20,
) {
  const server = { failing: false };
  const problem = (status: number, type: string) => ({
    status,
    contentType: "application/problem+json",
    json: {
      type: `urn:tripmind:problem:${type}`,
      title: "Problem",
      status,
      detail: "Problem",
    },
  });
  await page.route(
    // The page itself has the same path on the dev server's port.
    (url) => url.port === "8080" && url.pathname === "/admin/stop-reports",
    (route) => {
      if (server.failing) {
        return route.fulfill(problem(500, "internal-error"));
      }
      const query = new URL(route.request().url()).searchParams;
      if (
        ["scheduleId", "runId"].some((name) => {
          const value = query.get(name);
          return value !== null && !uuid.test(value);
        })
      ) {
        return route.fulfill(problem(400, "invalid-stop-report-query"));
      }
      const matching = reports.filter(
        (report) =>
          [null, report.reason].includes(query.get("reason")) &&
          [null, report.mode].includes(query.get("mode")) &&
          [null, report.scheduleId].includes(query.get("scheduleId")) &&
          [null, report.originatingRunId].includes(query.get("runId")),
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
  return server;
}

/**
 * Serves the administrator detail of each report, and 404 for any other id.
 * While `failing` is set every read answers 500.
 */
export async function mockAdminStopReport(
  page: Page,
  details: { reportId: string }[],
) {
  const server = { failing: false };
  const problem = (status: number, type: string) => ({
    status,
    contentType: "application/problem+json",
    json: {
      type: `urn:tripmind:problem:${type}`,
      title: "Problem",
      status,
      detail: "Problem",
    },
  });
  await page.route(
    (url) =>
      url.port === "8080" &&
      /^\/admin\/stop-reports\/[^/]+$/.test(url.pathname),
    (route) => {
      if (server.failing) {
        return route.fulfill(problem(500, "internal-error"));
      }
      const reportId = new URL(route.request().url()).pathname
        .split("/")
        .at(-1);
      const found = details.find((detail) => detail.reportId === reportId);
      return route.fulfill(
        found ? { json: found } : problem(404, "stop-report-not-found"),
      );
    },
  );
  return server;
}
