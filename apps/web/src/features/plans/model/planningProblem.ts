import { z } from "zod";
import { ApiError, type FieldError } from "@/shared/api";
import {
  draftSchema,
  evaluationSchema,
  violationSchema,
  type PlanningDraft,
  type PlanningEvaluation,
  type PlanningViolation,
} from "../api/planningSchemas";

/** The owner and reset of a start refused by the daily allowance. */
export interface AllowanceRefusal {
  scope: "individual" | "group";
  dailyLimit: number;
  accountingDate: string;
  resetAt: string;
}

export type PlanningProblem =
  | { kind: "unauthenticated" }
  | { kind: "accessDenied" }
  | { kind: "groupNotFound" }
  | { kind: "sessionNotFound" }
  | { kind: "placeNotFound" }
  | { kind: "scheduleNotFound" }
  | { kind: "invalidQuery"; parameters: string[] }
  | { kind: "groupBudgetRequired" }
  | { kind: "openSessionLimit" }
  | {
      kind: "sessionClosed";
      state: "saved" | "cancelled";
      scheduleId: string | null;
    }
  | {
      kind: "revisionStale";
      currentInputRevision: number;
      currentDraft: PlanningDraft;
    }
  | { kind: "estimateChanged"; evaluation: PlanningEvaluation }
  | {
      kind: "scheduleInvalid";
      violations: PlanningViolation[];
      evaluation: PlanningEvaluation;
    }
  | { kind: "idempotencyKeyReused" }
  | { kind: "runNotFound" }
  | { kind: "agentTripInputsInvalid" }
  | { kind: "planningModeConflict" }
  | { kind: "agentQueueUnavailable" }
  | { kind: "agentProposalUnavailable" }
  | { kind: "agentSelectionStale" }
  | { kind: "agentSelectionNotEditable" }
  | { kind: "agentSelectionNotConfirmable" }
  | { kind: "agentInputRevisionStale" }
  | { kind: "agentRunLimitReached" }
  | { kind: "agentResultUnavailable" }
  | { kind: "agentResultStale" }
  | { kind: "agentResultNotEditable" }
  | { kind: "agentStreamUnavailable"; retryAfterSeconds: number | null }
  | ({ kind: "agentAllowanceExhausted" } & AllowanceRefusal)
  | ({ kind: "agentAllowanceDisabled" } & AllowanceRefusal)
  | { kind: "invalidInput"; errors: FieldError[] }
  | { kind: "unavailable" }
  | { kind: "error" };

const closedSession = z.object({
  state: z.enum(["saved", "cancelled"]),
  scheduleId: z.string().nullable(),
});

const staleRevision = z.object({
  currentInputRevision: z.number().int().min(1),
  currentDraft: draftSchema,
});

const changedEstimate = z.object({ evaluation: evaluationSchema });

const invalidSchedule = z.object({
  violations: z.array(violationSchema).min(1),
  evaluation: evaluationSchema,
});

const allowanceRefusal = z.object({
  scope: z.enum(["individual", "group"]),
  dailyLimit: z.number().int().min(0).max(100),
  accountingDate: z.iso.date(),
  resetAt: z.iso.datetime({ offset: true }),
});

const rejectedQuery = z.object({
  invalidParameters: z.array(z.object({ name: z.string().min(1) })).min(1),
});

const problemType = (name: string) => `urn:tripmind:problem:${name}`;

/**
 * Decodes a failed planning request into the outcome a screen recovers from.
 * Only the documented problems are recognized; anything else, including a
 * network failure or an unexpected body, is a service error.
 */
export function describePlanningProblem(error: unknown): PlanningProblem {
  if (!(error instanceof ApiError)) return { kind: "error" };
  const { status, problem } = error;
  if (status === 401) return { kind: "unauthenticated" };
  const is = (name: string, expected: number) =>
    status === expected && problem.type === problemType(name);
  if (is("access-denied", 403)) return { kind: "accessDenied" };
  if (is("group-not-found", 404)) return { kind: "groupNotFound" };
  if (is("planning-session-not-found", 404)) return { kind: "sessionNotFound" };
  if (is("place-not-found", 404)) return { kind: "placeNotFound" };
  if (is("schedule-not-found", 404)) return { kind: "scheduleNotFound" };
  if (is("agent-run-not-found", 404)) return { kind: "runNotFound" };
  if (is("invalid-planning-query", 400)) {
    const rejected = rejectedQuery.safeParse(problem);
    return rejected.success
      ? {
          kind: "invalidQuery",
          parameters: rejected.data.invalidParameters.map(({ name }) => name),
        }
      : { kind: "error" };
  }
  if (is("group-budget-required", 409)) return { kind: "groupBudgetRequired" };
  if (is("open-session-limit", 409)) return { kind: "openSessionLimit" };
  if (is("planning-session-closed", 409)) {
    const closed = closedSession.safeParse(problem);
    return closed.success
      ? { kind: "sessionClosed", ...closed.data }
      : { kind: "error" };
  }
  if (is("planning-revision-stale", 409)) {
    const stale = staleRevision.safeParse(problem);
    return stale.success
      ? { kind: "revisionStale", ...stale.data }
      : { kind: "error" };
  }
  if (is("estimate-changed", 409)) {
    const changed = changedEstimate.safeParse(problem);
    return changed.success
      ? { kind: "estimateChanged", ...changed.data }
      : { kind: "error" };
  }
  if (is("idempotency-key-reused", 409))
    return { kind: "idempotencyKeyReused" };
  if (is("agent-trip-inputs-invalid", 409))
    return { kind: "agentTripInputsInvalid" };
  if (is("planning-mode-conflict", 409))
    return { kind: "planningModeConflict" };
  if (is("agent-proposal-unavailable", 409))
    return { kind: "agentProposalUnavailable" };
  if (is("agent-selection-stale", 409)) return { kind: "agentSelectionStale" };
  if (is("agent-selection-not-editable", 409))
    return { kind: "agentSelectionNotEditable" };
  if (is("agent-selection-not-confirmable", 409))
    return { kind: "agentSelectionNotConfirmable" };
  if (is("agent-input-revision-stale", 409))
    return { kind: "agentInputRevisionStale" };
  if (is("agent-run-limit-reached", 409))
    return { kind: "agentRunLimitReached" };
  if (is("agent-result-unavailable", 409))
    return { kind: "agentResultUnavailable" };
  if (is("agent-result-stale", 409)) return { kind: "agentResultStale" };
  if (is("agent-result-not-editable", 409))
    return { kind: "agentResultNotEditable" };
  if (is("agent-stream-unavailable", 503)) {
    return {
      kind: "agentStreamUnavailable",
      retryAfterSeconds: error.retryAfterSeconds ?? null,
    };
  }
  for (const [name, kind] of [
    ["agent-daily-allowance-exhausted", "agentAllowanceExhausted"],
    ["agent-daily-allowance-disabled", "agentAllowanceDisabled"],
  ] as const) {
    if (is(name, 429)) {
      const refusal = allowanceRefusal.safeParse(problem);
      return refusal.success ? { kind, ...refusal.data } : { kind: "error" };
    }
  }
  if (is("agent-queue-unavailable", 503))
    return { kind: "agentQueueUnavailable" };
  if (is("schedule-invalid", 422)) {
    const invalid = invalidSchedule.safeParse(problem);
    return invalid.success
      ? { kind: "scheduleInvalid", ...invalid.data }
      : { kind: "error" };
  }
  if (is("invalid-input", 422)) {
    return { kind: "invalidInput", errors: problem.errors ?? [] };
  }
  if (is("places-unavailable", 503)) return { kind: "unavailable" };
  return { kind: "error" };
}
