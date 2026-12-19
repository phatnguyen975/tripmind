import { ApiError } from "@/shared/api";

export type StopReportProblem =
  | { kind: "staleRevision"; currentRevision: number }
  | { kind: "duplicate" }
  | { kind: "invalidInput" }
  | { kind: "invalidListQuery" }
  | { kind: "scheduleNotFound" }
  | { kind: "reportNotFound" }
  | { kind: "unauthenticated" }
  | { kind: "accessDenied" }
  | { kind: "error" };

const problemType = (name: string) => `urn:tripmind:problem:${name}`;

/**
 * Decodes a failed stop report request into the outcome a screen recovers
 * from. Anything else, including a network failure or an unexpected body, is
 * a service error.
 */
export function describeStopReportProblem(error: unknown): StopReportProblem {
  if (!(error instanceof ApiError)) return { kind: "error" };
  const { status, problem } = error;
  if (status === 401) return { kind: "unauthenticated" };
  const is = (name: string, expected: number) =>
    status === expected && problem.type === problemType(name);
  if (is("stop-report-revision-stale", 409)) {
    const { currentRevision } = problem;
    if (
      typeof currentRevision === "number" &&
      Number.isInteger(currentRevision) &&
      currentRevision >= 1
    ) {
      return { kind: "staleRevision", currentRevision };
    }
  }
  if (is("stop-report-duplicate", 409)) return { kind: "duplicate" };
  if (is("invalid-input", 422)) return { kind: "invalidInput" };
  if (is("invalid-stop-report-query", 400)) return { kind: "invalidListQuery" };
  if (is("schedule-not-found", 404)) return { kind: "scheduleNotFound" };
  if (is("stop-report-not-found", 404)) return { kind: "reportNotFound" };
  if (is("access-denied", 403)) return { kind: "accessDenied" };
  return { kind: "error" };
}
