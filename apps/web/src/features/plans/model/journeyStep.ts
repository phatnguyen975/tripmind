import type { AgentRun } from "../api/agentRunSchemas";

export type JourneyStep = "proposal" | "build" | "review";

/**
 * Where a run stands in the three planning steps. A selection that waits for
 * confirmation is back at the proposal, even after an earlier generation.
 */
export function journeyStep({
  state,
  phase,
  resultAvailable,
}: Pick<AgentRun, "state" | "phase" | "resultAvailable">): JourneyStep {
  if (state === "awaitingConfirmation" || phase === "proposal") {
    return "proposal";
  }
  const working = state === "queued" || state === "processing";
  return resultAvailable && !working ? "review" : "build";
}
