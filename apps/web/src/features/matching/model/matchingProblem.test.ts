import { describe, expect, it } from "vitest";
import { ApiError } from "@/shared/api";
import { describeMatchingProblem } from "./matchingProblem";

function makeApiError(status: number, typeName: string) {
  return new ApiError({
    type: `urn:tripmind:problem:${typeName}`,
    title: "Error",
    status,
    detail: "Detail",
  });
}

describe("describeMatchingProblem", () => {
  it.each([
    [401, "invalid-access-token", "unauthenticated"],
    [403, "access-denied", "accessDenied"],
    [404, "member-not-found", "memberNotFound"],
    [409, "matching-consent-required", "consentRequired"],
    [409, "matching-interests-required", "interestsRequired"],
    [409, "idempotency-key-reused", "idempotencyKeyReused"],
    [400, "invalid-matching-query", "invalidQuery"],
    [400, "invalid-member-report-query", "invalidQuery"],
    [422, "invalid-input", "invalidInput"],
    [503, "matching-unavailable", "unavailable"],
    [500, "internal-error", "error"],
  ] as const)("maps %i %s to %s", (status, typeName, expectedKind) => {
    expect(describeMatchingProblem(makeApiError(status, typeName))).toEqual({
      kind: expectedKind,
    });
  });

  it("maps non-ApiError values to networkError", () => {
    expect(describeMatchingProblem(new TypeError("Failed to fetch"))).toEqual({
      kind: "networkError",
    });
  });
});
