// Evaluation fixtures in the shapes of the planning contract. This file
// imports no test server, so the browser tests can share it.
import { an, linh, minh } from "./plannerFixtures.ts";

export const evaluationDigest = "e1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e";

const names: Record<string, string> = {
  [linh]: "Linh",
  [minh]: "Minh",
  [an]: "An",
};

export interface PersonFixture {
  id: string;
  estimateVnd?: number;
  complete?: boolean;
  exceedsApplicableCap?: boolean;
}

export function personEstimate({
  id,
  estimateVnd = 0,
  complete = true,
  exceedsApplicableCap = false,
}: PersonFixture) {
  return {
    participantId: id,
    displayName: names[id],
    estimateVnd,
    complete,
    exceedsApplicableCap,
  };
}

export function violationBody(
  code: string,
  message: string,
  extra: Record<string, unknown> = {},
) {
  return {
    code,
    message,
    date: null,
    civilDate: null,
    stopId: null,
    participantId: null,
    optionId: null,
    ...extra,
  };
}

export function warningBody(
  code: string,
  message: string,
  extra: Record<string, unknown> = {},
) {
  return {
    code,
    message,
    date: "2026-12-12",
    civilDate: null,
    stopId: null,
    ...extra,
  };
}

/** A complete evaluation body: Linh's 90,000 VND against 1,000,000 VND. */
export function evaluationBody(overrides: Record<string, unknown> = {}) {
  return {
    evaluatedAt: "2026-12-07T03:05:00Z",
    release: { version: "hcm-r1" },
    inputRevision: 2,
    draftRevision: 5,
    budget: { kind: "individual", amountVnd: 1000000 },
    participants: [personEstimate({ id: linh, estimateVnd: 90000 })],
    stops: [],
    totalVnd: 90000,
    violations: [],
    warnings: [],
    saveable: true,
    estimateDigest: evaluationDigest,
    ...overrides,
  };
}
