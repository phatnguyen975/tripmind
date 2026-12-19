import { http, HttpResponse, type JsonBodyType } from "msw";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import {
  groupAgentReport,
  individualManualReport,
} from "../../../../tests/support/stopFeedbackFixtures";
import {
  createStopReport,
  listMyStopReports,
  listScheduleStopReports,
} from "./stopReportsApi";

const api = "http://127.0.0.1:8080";
const scheduleId = individualManualReport.scheduleId;
const stopId = individualManualReport.stop.stopId;
const page = { items: [groupAgentReport], nextCursor: "next" };

function client() {
  const sessionManager = createSessionManager({ baseUrl: api });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "member-token",
    expiresIn: 3600,
    account: {
      id: "member-1",
      role: "member",
      displayName: "Linh",
      avatarUrl: null,
    },
  });
  return createHttpClient({ baseUrl: api, sessionManager });
}

/** Records every request and answers it with `body`. */
function capture(body: JsonBodyType, status = 200) {
  const requests: Request[] = [];
  server.use(
    http.all(`${api}/*`, ({ request }) => {
      requests.push(request.clone());
      return HttpResponse.json(body, { status });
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

it("submits only the revision, stop and reason", async () => {
  const requests = capture(individualManualReport, 201);
  const submission = {
    revision: 1,
    stopId,
    reason: "closed" as const,
    note: "not part of the contract",
  };

  await expect(
    createStopReport(client(), scheduleId, submission, { locale: "en" }),
  ).resolves.toEqual(individualManualReport);

  expect(requests.map(asked)).toEqual([
    {
      method: "POST",
      path: `/schedules/${scheduleId}/stop-reports`,
      query: [],
      authorization: "Bearer member-token",
      language: "en",
    },
  ]);
  expect(await requests[0].json()).toEqual({
    revision: 1,
    stopId,
    reason: "closed",
  });
});

it("encodes the schedule id in the submission and list paths", async () => {
  const requests = capture(individualManualReport, 201);
  await createStopReport(
    client(),
    "a/b?c",
    { revision: 1, stopId, reason: "closed" },
    { locale: "vi" },
  ).catch(() => undefined);
  await listScheduleStopReports(client(), "a/b?c", {
    locale: "vi",
    signal: signal(),
  }).catch(() => undefined);

  expect(requests.map((request) => asked(request).path)).toEqual([
    "/schedules/a%2Fb%3Fc/stop-reports",
    "/schedules/a%2Fb%3Fc/stop-reports",
  ]);
});

it("lists a schedule's reports with every filter, each once", async () => {
  const requests = capture(page);

  await expect(
    listScheduleStopReports(client(), scheduleId, {
      locale: "en",
      signal: signal(),
      reason: "too_far",
      stopId,
      revision: 2,
      limit: 50,
      cursor: "a+b=",
    }),
  ).resolves.toEqual(page);

  expect(requests.map(asked)).toEqual([
    {
      method: "GET",
      path: `/schedules/${scheduleId}/stop-reports`,
      query: [
        ["reason", "too_far"],
        ["stopId", stopId],
        ["revision", "2"],
        ["limit", "50"],
        ["cursor", "a+b="],
      ],
      authorization: "Bearer member-token",
      language: "en",
    },
  ]);
});

it("lists the member's reports with their filters", async () => {
  const requests = capture(page);

  await expect(
    listMyStopReports(client(), {
      locale: "vi",
      signal: signal(),
      reason: "poor_fit",
      limit: 2,
      cursor: "next",
    }),
  ).resolves.toEqual(page);

  expect(requests.map(asked)).toEqual([
    {
      method: "GET",
      path: "/stop-reports",
      query: [
        ["reason", "poor_fit"],
        ["limit", "2"],
        ["cursor", "next"],
      ],
      authorization: "Bearer member-token",
      language: "vi",
    },
  ]);
});

it.each([undefined, null, "" as const])(
  "sends no parameter for a filter that is %j",
  async (value) => {
    const requests = capture(page);
    const options = {
      locale: "vi" as const,
      signal: signal(),
      reason: value,
      cursor: value,
    };

    await listScheduleStopReports(client(), scheduleId, {
      ...options,
      stopId: value,
    });
    await listMyStopReports(client(), options);

    expect(requests.map((request) => new URL(request.url).search)).toEqual([
      "",
      "",
    ]);
  },
);

it.each([
  [
    "the schedule list",
    (aborted: AbortSignal) =>
      listScheduleStopReports(client(), scheduleId, {
        locale: "vi",
        signal: aborted,
      }),
  ],
  [
    "the member's list",
    (aborted: AbortSignal) =>
      listMyStopReports(client(), { locale: "vi", signal: aborted }),
  ],
])("cancels %s with its signal", async (_, read) => {
  capture(page);
  const controller = new AbortController();
  controller.abort();

  await expect(read(controller.signal)).rejects.toMatchObject({
    name: "AbortError",
  });
});

describe("a body outside the contract", () => {
  const crowded = { ...individualManualReport, reason: "crowded" };

  it.each([
    [
      "a submission",
      crowded,
      () =>
        createStopReport(
          client(),
          scheduleId,
          { revision: 1, stopId, reason: "closed" },
          { locale: "vi" },
        ),
    ],
    [
      "the schedule list",
      { items: [crowded], nextCursor: null },
      () =>
        listScheduleStopReports(client(), scheduleId, {
          locale: "vi",
          signal: signal(),
        }),
    ],
    [
      "the member's list",
      { items: [crowded], nextCursor: null },
      () => listMyStopReports(client(), { locale: "vi", signal: signal() }),
    ],
  ])("is rejected for %s", async (_, body, send) => {
    capture(body);

    await expect(send()).rejects.toThrow();
  });
});
