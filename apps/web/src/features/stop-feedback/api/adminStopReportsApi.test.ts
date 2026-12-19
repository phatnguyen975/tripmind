import { http, HttpResponse, type JsonBodyType } from "msw";
import { expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import {
  adminAgentReport,
  agentReportDetail,
} from "../../../../tests/support/stopFeedbackFixtures";
import {
  getAdminStopReport,
  listAdminStopReports,
} from "./adminStopReportsApi";

const api = "http://127.0.0.1:8080";
const page = { items: [adminAgentReport], nextCursor: "next" };
const reportId = adminAgentReport.reportId;

function client() {
  const sessionManager = createSessionManager({ baseUrl: api });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "admin-token",
    expiresIn: 3600,
    account: {
      id: "admin-1",
      role: "admin",
      displayName: "An",
      avatarUrl: null,
    },
  });
  return createHttpClient({ baseUrl: api, sessionManager });
}

/** Records every request and answers it with `body`. */
function capture(body: JsonBodyType) {
  const requests: Request[] = [];
  server.use(
    http.all(`${api}/*`, ({ request }) => {
      requests.push(request.clone());
      return HttpResponse.json(body);
    }),
  );
  return requests;
}

/** What a request asked for, with each query parameter as often as sent. */
function asked(request: Request) {
  const url = new URL(request.url);
  return {
    method: request.method,
    path: url.pathname,
    query: [...url.searchParams],
    authorization: request.headers.get("Authorization"),
    language: request.headers.get("Accept-Language"),
  };
}

const signal = () => new AbortController().signal;

it("lists reports with every filter as given, each once", async () => {
  const requests = capture(page);

  await expect(
    listAdminStopReports(client(), {
      locale: "en",
      signal: signal(),
      reason: "too_far",
      mode: "agent",
      scheduleId: " not-a-uuid ",
      runId: "RUN-42",
      limit: 50,
      cursor: "a+b=",
    }),
  ).resolves.toEqual(page);

  expect(requests.map(asked)).toEqual([
    {
      method: "GET",
      path: "/admin/stop-reports",
      query: [
        ["reason", "too_far"],
        ["mode", "agent"],
        ["scheduleId", " not-a-uuid "],
        ["runId", "RUN-42"],
        ["limit", "50"],
        ["cursor", "a+b="],
      ],
      authorization: "Bearer admin-token",
      language: "en",
    },
  ]);
});

it.each([undefined, null, "" as const])(
  "sends no parameter for a filter that is %j",
  async (value) => {
    const requests = capture(page);

    await listAdminStopReports(client(), {
      locale: "vi",
      signal: signal(),
      reason: value,
      mode: value,
      scheduleId: value,
      runId: value,
      cursor: value,
    });

    expect(requests.map((request) => new URL(request.url).search)).toEqual([
      "",
    ]);
  },
);

it("reads one report", async () => {
  const requests = capture(agentReportDetail);

  await expect(
    getAdminStopReport(client(), reportId, { locale: "vi", signal: signal() }),
  ).resolves.toEqual(agentReportDetail);

  expect(requests.map(asked)).toEqual([
    {
      method: "GET",
      path: `/admin/stop-reports/${reportId}`,
      query: [],
      authorization: "Bearer admin-token",
      language: "vi",
    },
  ]);
});

it("encodes the report id", async () => {
  const requests = capture(agentReportDetail);

  await getAdminStopReport(client(), "a/b?c", {
    locale: "vi",
    signal: signal(),
  });

  expect(requests.map((request) => asked(request).path)).toEqual([
    "/admin/stop-reports/a%2Fb%3Fc",
  ]);
});

it.each([
  [
    "the list",
    (aborted: AbortSignal) =>
      listAdminStopReports(client(), { locale: "vi", signal: aborted }),
  ],
  [
    "a report",
    (aborted: AbortSignal) =>
      getAdminStopReport(client(), reportId, {
        locale: "vi",
        signal: aborted,
      }),
  ],
])("cancels %s with its signal", async (_, read) => {
  capture(page);
  const controller = new AbortController();
  controller.abort();

  await expect(read(controller.signal)).rejects.toMatchObject({
    name: "AbortError",
  });
});

it.each([
  [
    "the list",
    { items: [{ ...adminAgentReport, mode: "auto" }], nextCursor: null },
    () => listAdminStopReports(client(), { locale: "vi", signal: signal() }),
  ],
  [
    "a report",
    { ...agentReportDetail, runEvidence: null },
    () =>
      getAdminStopReport(client(), reportId, {
        locale: "vi",
        signal: signal(),
      }),
  ],
])("rejects a body outside the contract for %s", async (_, body, send) => {
  capture(body);

  await expect(send()).rejects.toMatchObject({ name: "ZodError" });
});
