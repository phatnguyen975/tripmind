import { describe, expect, it } from "vitest";
import { ApiError, type ProblemDetails } from "@/shared/api";
import {
  evaluationBody,
  linh,
  personEstimate,
  stopUuid,
  violationBody,
} from "../../../../tests/support/plans";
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
    [problem("place-not-found", 404), { kind: "placeNotFound" }],
    [problem("internal-error", 500), { kind: "error" }],
    [
      problem("agent-result-unavailable", 409),
      { kind: "agentResultUnavailable" },
    ],
    [problem("agent-result-stale", 409), { kind: "agentResultStale" }],
    [
      problem("agent-result-not-editable", 409),
      { kind: "agentResultNotEditable" },
    ],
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

  it("keeps the current revisions and draft of a stale write", () => {
    // The contract's stale example, with a stop in the current draft.
    const currentDraft = {
      draftRevision: 6,
      itinerary: [
        {
          date: "2026-12-12",
          stops: [
            {
              stopId: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
              place: {
                placeId: "p015",
                nameVi: "Nhà thờ Đức Bà Sài Gòn",
                nameEn: "Saigon Notre-Dame Cathedral Basilica",
                indoorOutdoor: "outdoor",
                available: true,
              },
              startMinute: 540,
              endMinute: 600,
              selections: [],
            },
          ],
        },
      ],
    };
    expect(
      describePlanningProblem(
        problem("planning-revision-stale", 409, {
          title: "This plan changed elsewhere",
          currentInputRevision: 3,
          currentDraft,
        }),
      ),
    ).toEqual({
      kind: "revisionStale",
      currentInputRevision: 3,
      currentDraft,
    });
  });

  it("keeps the revised evaluation of a changed estimate", () => {
    // The contract's estimate-changed example: Linh now at 95,000 VND.
    const evaluation = evaluationBody({
      participants: [personEstimate({ id: linh, estimateVnd: 95000 })],
      totalVnd: 95000,
      estimateDigest: "e1.7c1e3a5b9d0f2a4c6e8b0d2f4a6c8e0b",
    });
    expect(
      describePlanningProblem(problem("estimate-changed", 409, { evaluation })),
    ).toEqual({ kind: "estimateChanged", evaluation });
  });

  it("keeps every violation and the evaluation of a schedule that is invalid", () => {
    const violations = [
      violationBody("travelGap", "Leave at least 8 minutes to ride.", {
        date: "2026-12-12",
        stopId: stopUuid(1),
      }),
      violationBody("visitChargeUnresolved", "The charge is unknown.", {
        stopId: stopUuid(2),
        participantId: linh,
      }),
    ];
    const evaluation = evaluationBody({ violations, saveable: false });
    expect(
      describePlanningProblem(
        problem("schedule-invalid", 422, { violations, evaluation }),
      ),
    ).toEqual({ kind: "scheduleInvalid", violations, evaluation });
  });

  it("recognizes a Save key that an accepted Save used for another submission", () => {
    expect(
      describePlanningProblem(problem("idempotency-key-reused", 409)),
    ).toEqual({ kind: "idempotencyKeyReused" });
  });

  it("maps each rejected Agent start to its own outcome", () => {
    const currentDraft = { draftRevision: 5, itinerary: [] };
    const rejected = [
      problem("planning-revision-stale", 409, {
        currentInputRevision: 2,
        currentDraft,
      }),
      problem("group-budget-required", 409),
      problem("agent-trip-inputs-invalid", 409),
      problem("planning-mode-conflict", 409),
      problem("planning-session-closed", 409, {
        state: "cancelled",
        scheduleId: null,
      }),
      problem("idempotency-key-reused", 409),
      problem("agent-queue-unavailable", 503),
      problem("places-unavailable", 503),
      problem("agent-run-not-found", 404),
    ];
    expect(rejected.map(describePlanningProblem)).toEqual([
      { kind: "revisionStale", currentInputRevision: 2, currentDraft },
      { kind: "groupBudgetRequired" },
      { kind: "agentTripInputsInvalid" },
      { kind: "planningModeConflict" },
      { kind: "sessionClosed", state: "cancelled", scheduleId: null },
      { kind: "idempotencyKeyReused" },
      { kind: "agentQueueUnavailable" },
      { kind: "unavailable" },
      { kind: "runNotFound" },
    ]);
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
    [
      "a stale write without its current draft",
      problem("planning-revision-stale", 409, { currentInputRevision: 3 }),
    ],
    [
      "a changed estimate without its evaluation",
      problem("estimate-changed", 409),
    ],
    [
      "an invalid schedule without its evaluation",
      problem("schedule-invalid", 422, {
        violations: [violationBody("scheduleEmpty", "Add a stop.")],
      }),
    ],
    [
      "an invalid schedule without violations",
      problem("schedule-invalid", 422, { evaluation: evaluationBody() }),
    ],
    [
      "an invalid schedule with an empty violation list",
      problem("schedule-invalid", 422, {
        violations: [],
        evaluation: evaluationBody(),
      }),
    ],
    ["a malformed Save key", problem("invalid-idempotency-key", 400)],
    ["a network failure", new TypeError("Failed to fetch")],
    ["a schema mismatch", new Error("Invalid response")],
  ])("treats %s as a service error", (_name, error) => {
    expect(describePlanningProblem(error)).toEqual({ kind: "error" });
  });
});

describe("describePlanningProblem for Agent selections", () => {
  const conflicts = [
    ["agent-proposal-unavailable", "agentProposalUnavailable"],
    ["agent-selection-stale", "agentSelectionStale"],
    ["agent-selection-not-editable", "agentSelectionNotEditable"],
    ["agent-selection-not-confirmable", "agentSelectionNotConfirmable"],
    ["agent-input-revision-stale", "agentInputRevisionStale"],
    ["agent-run-limit-reached", "agentRunLimitReached"],
  ] as const;

  it.each(conflicts)("maps %s", (type, kind) => {
    expect(describePlanningProblem(problem(type, 409))).toEqual({ kind });
  });

  it("keeps all selection and confirmation outcomes distinct", () => {
    const outcomes = [
      ...conflicts.map(([type]) => problem(type, 409)),
      problem("planning-session-closed", 409, {
        state: "cancelled",
        scheduleId: null,
      }),
      problem("agent-queue-unavailable", 503),
    ].map((error) => describePlanningProblem(error).kind);

    expect(new Set(outcomes).size).toBe(8);
  });
});

describe("describePlanningProblem for a refused start", () => {
  const refusal = {
    scope: "group",
    dailyLimit: 10,
    accountingDate: "2026-12-20",
    resetAt: "2026-12-21T00:00:00+07:00",
  } as const;

  it.each([
    ["agent-daily-allowance-exhausted", "agentAllowanceExhausted"],
    ["agent-daily-allowance-disabled", "agentAllowanceDisabled"],
  ] as const)("maps 429 %s with its scope, limit and reset", (type, kind) => {
    expect(
      describePlanningProblem(
        problem(type, 429, refusal as Partial<ProblemDetails>),
      ),
    ).toEqual({ kind, ...refusal });
  });

  it.each(["scope", "dailyLimit", "accountingDate", "resetAt"])(
    "falls back to the generic problem without %s",
    (field) => {
      const partial = Object.fromEntries(
        Object.entries(refusal).filter(([name]) => name !== field),
      );
      for (const type of [
        "agent-daily-allowance-exhausted",
        "agent-daily-allowance-disabled",
      ]) {
        expect(
          describePlanningProblem(
            problem(type, 429, partial as Partial<ProblemDetails>),
          ),
        ).toEqual({ kind: "error" });
      }
    },
  );
});
