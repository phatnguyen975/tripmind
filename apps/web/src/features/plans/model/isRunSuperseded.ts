import type { AgentRun } from "../api/agentRunSchemas";

const supersededCodes = ["inputsChanged", "superseded"];

/**
 * Whether changed trip inputs or a newer run have replaced this one. The
 * session's inputs can be newer than the shown run's actions.
 */
export const isRunSuperseded = (run: AgentRun, inputRevision: number) =>
  run.inputRevision < inputRevision ||
  supersededCodes.includes(run.outcome?.code ?? "");
