import { describe, expect, it } from "vitest";
import type { AgentProposal } from "../api/agentRunSchemas";
import { isProposalConfirmable } from "./proposalConfirmability";

const linh = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";
const minh = "9a0c5e6f-7a81-4e7a-b1d2-4f6d2a1b8c3e";

function candidate(placeId: string, participantIds: string[]) {
  return {
    place: {
      placeId,
      nameVi: "Phố đi bộ Nguyễn Huệ",
      nameEn: null,
      indoorOutdoor: "outdoor" as const,
      available: true,
    },
    scores: participantIds.map((participantId) => ({
      participantId,
      score: 8,
      rationale: "Phù hợp.",
    })),
  };
}

function proposal(
  candidates: ReturnType<typeof candidate>[],
  kind: "complete" | "partial" = "complete",
): AgentProposal {
  const shared = {
    runId: "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13",
    inputRevision: 1,
    release: { version: "hcm-r1" },
    language: "vi" as const,
    candidates,
    dayFrame: [],
  };
  return kind === "partial"
    ? { ...shared, kind, selection: null }
    : {
        ...shared,
        kind,
        selection: {
          selectionRevision: 1,
          pinnedPlaceIds: [],
          removedPlaceIds: [],
          confirmed: false,
        },
      };
}

const both = [linh, minh];

describe("isProposalConfirmable", () => {
  it("accepts one score per participant on every candidate", () => {
    const full = proposal([
      candidate("p017", both),
      candidate("p015", [minh, linh]),
    ]);

    expect(isProposalConfirmable(full, both)).toBe(true);
  });

  it.each([
    ["a partial proposal", proposal([candidate("p017", both)], "partial")],
    [
      "a participant without a score",
      proposal([candidate("p017", both), candidate("p015", [linh])]),
    ],
    [
      "a participant scored twice",
      proposal([candidate("p017", [linh, minh, linh])]),
    ],
    ["no candidates", proposal([])],
  ])("refuses %s", (_name, rejected) => {
    expect(isProposalConfirmable(rejected, both)).toBe(false);
  });
});
