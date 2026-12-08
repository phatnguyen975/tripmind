import { describe, expect, it } from "vitest";
import { ApiError, type ProblemDetails } from "@/shared/api";
import { describePlanningProblem } from "./planningProblem";

const problem = (
  type: string,
  status: number,
  extra: Partial<ProblemDetails> = {},
): ApiError =>
  new ApiError({
    type: `urn:tripmind:problem:${type}`,
    title: "Problem",
    status,
    detail: "Problem",
    ...extra,
  });

describe("describePlanningProblem", () => {
  it.each([
    [problem("invalid-access-token", 401), { kind: "unauthenticated" }],
    [problem("access-denied", 403), { kind: "accessDenied" }],
    [problem("group-not-found", 404), { kind: "groupNotFound" }],
    [problem("planning-session-not-found", 404), { kind: "sessionNotFound" }],
    [problem("group-budget-required", 409), { kind: "groupBudgetRequired" }],
    [problem("open-session-limit", 409), { kind: "openSessionLimit" }],
    [problem("places-unavailable", 503), { kind: "unavailable" }],
    [problem("internal-error", 500), { kind: "error" }],
  ] as const)("maps %s", (error, expected) => {
    expect(describePlanningProblem(error)).toEqual(expected);
  });

  it("keeps the state and schedule of a closed session", () => {
    expect(
      describePlanningProblem(
        problem("planning-session-closed", 409, {
          state: "saved",
          scheduleId: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
        }),
      ),
    ).toEqual({
      kind: "sessionClosed",
      state: "saved",
      scheduleId: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
    });
    expect(
      describePlanningProblem(
        problem("planning-session-closed", 409, {
          state: "cancelled",
          scheduleId: null,
        }),
      ),
    ).toEqual({ kind: "sessionClosed", state: "cancelled", scheduleId: null });
  });

  it("keeps every field pointer of an invalid input", () => {
    const errors = [
      {
        pointer: "/days/0/date",
        code: "invalid" as const,
        message: "Choose a first date from today to 365 days ahead.",
      },
      {
        pointer: "/days/1/opensAtMinute",
        code: "invalid" as const,
        message: "These hours overlap.",
      },
      {
        pointer: "/startingPlaceId",
        code: "invalid" as const,
        message: "Not in the active release.",
      },
      {
        pointer: "/individualBudgetVnd",
        code: "required" as const,
        message: "Required.",
      },
    ];
    expect(
      describePlanningProblem(problem("invalid-input", 422, { errors })),
    ).toEqual({ kind: "invalidInput", errors });
  });

  it.each([
    ["an undocumented problem type", problem("something-new", 409)],
    [
      "a body that is not a problem",
      new ApiError({
        type: "about:blank",
        title: "Bad Gateway",
        status: 502,
        detail: "Bad Gateway",
      }),
    ],
    [
      "a closed session without a state",
      problem("planning-session-closed", 409),
    ],
    ["a network failure", new TypeError("Failed to fetch")],
    ["a schema mismatch", new Error("Invalid response")],
  ])("treats %s as a service error", (_name, error) => {
    expect(describePlanningProblem(error)).toEqual({ kind: "error" });
  });
});
