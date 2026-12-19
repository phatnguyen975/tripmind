import { expect, it } from "vitest";
import { ApiError } from "@/shared/api";
import { describeStopReportProblem } from "./stopReportProblem";

function rejection(status: number, type: string, extra: object = {}) {
  return new ApiError({
    type: `urn:tripmind:problem:${type}`,
    title: "Problem",
    status,
    detail: "Problem",
    ...extra,
  });
}

const stale = "stop-report-revision-stale";

it.each([
  [
    409,
    stale,
    { currentRevision: 2 },
    { kind: "staleRevision", currentRevision: 2 },
  ],
  [409, "stop-report-duplicate", {}, { kind: "duplicate" }],
  [422, "invalid-input", {}, { kind: "invalidInput" }],
  [400, "invalid-stop-report-query", {}, { kind: "invalidListQuery" }],
  [404, "schedule-not-found", {}, { kind: "scheduleNotFound" }],
  [401, "invalid-access-token", {}, { kind: "unauthenticated" }],
  [403, "access-denied", {}, { kind: "accessDenied" }],
  [404, "stop-report-not-found", {}, { kind: "reportNotFound" }],
])("reads %i %s", (status, type, extra, expected) => {
  expect(describeStopReportProblem(rejection(status, type, extra))).toEqual(
    expected,
  );
});

it.each([
  ["a stale revision without the current one", rejection(409, stale)],
  [
    "a current revision that is not a number",
    rejection(409, stale, { currentRevision: "2" }),
  ],
  ["a current revision below 1", rejection(409, stale, { currentRevision: 0 })],
  ["an unknown problem", rejection(409, "something-else")],
  ["a known type with another status", rejection(409, "schedule-not-found")],
  ["a server error", rejection(500, "internal-error")],
  ["a network failure", new TypeError("Failed to fetch")],
])("treats %s as a generic failure", (_, error) => {
  expect(describeStopReportProblem(error)).toEqual({ kind: "error" });
});
