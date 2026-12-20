import { ApiError } from "@/shared/api";

export type MatchingProblem =
  | { kind: "unauthenticated" }
  | { kind: "accessDenied" }
  | { kind: "memberNotFound" }
  | { kind: "consentRequired" }
  | { kind: "interestsRequired" }
  | { kind: "idempotencyKeyReused" }
  | { kind: "invalidQuery" }
  | { kind: "invalidInput" }
  | { kind: "unavailable" }
  | { kind: "networkError" }
  | { kind: "error" };

const problemType = (name: string) => `urn:tripmind:problem:${name}`;

/**
 * Maps a failed matching request into the recovery outcome rendered by the UI.
 */
export function describeMatchingProblem(error: unknown): MatchingProblem {
  if (!(error instanceof ApiError)) return { kind: "networkError" };
  const { status, problem } = error;
  if (status === 401) return { kind: "unauthenticated" };
  const is = (name: string, expected: number) =>
    status === expected && problem.type === problemType(name);
  if (is("access-denied", 403)) return { kind: "accessDenied" };
  if (is("member-not-found", 404)) return { kind: "memberNotFound" };
  if (is("matching-consent-required", 409)) return { kind: "consentRequired" };
  if (is("matching-interests-required", 409)) {
    return { kind: "interestsRequired" };
  }
  if (is("idempotency-key-reused", 409)) {
    return { kind: "idempotencyKeyReused" };
  }
  if (
    is("invalid-matching-query", 400) ||
    is("invalid-member-report-query", 400)
  ) {
    return { kind: "invalidQuery" };
  }
  if (is("invalid-input", 422)) return { kind: "invalidInput" };
  if (is("matching-unavailable", 503)) return { kind: "unavailable" };
  return { kind: "error" };
}
