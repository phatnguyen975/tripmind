import { describe, expect, it } from "vitest";
import { journeyStep } from "./journeyStep";

describe("journeyStep", () => {
  it.each([
    ["a proposal being checked", "processing", "proposal", false, "proposal"],
    [
      "a proposal awaiting review",
      "awaitingConfirmation",
      "proposal",
      false,
      "proposal",
    ],
    ["a partial proposal", "limited", "proposal", false, "proposal"],
    ["a queued generation", "queued", "generation", false, "build"],
    ["a repair with an earlier result", "processing", "repair", true, "build"],
    ["a generation that left nothing", "failed", "generation", false, "build"],
    ["a finished result", "completed", "generation", true, "review"],
    ["a limited result", "limited", "repair", true, "review"],
    [
      "a revised selection",
      "awaitingConfirmation",
      "generation",
      true,
      "proposal",
    ],
  ] as const)("places %s", (_name, state, phase, resultAvailable, step) => {
    expect(journeyStep({ state, phase, resultAvailable })).toBe(step);
  });
});
