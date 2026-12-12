import { z } from "zod";
import { revision } from "./planningSchemas";

// Wire shape of an Agent run snapshot. `milestone` and the outcome `code` are
// open sets, so a value this client does not know stays a plain string.
export const agentRunSchema = z.object({
  runId: z.uuid(),
  inputRevision: revision,
  progressRevision: revision,
  state: z.enum([
    "queued",
    "processing",
    "awaitingConfirmation",
    "completed",
    "limited",
    "failed",
    "cancelled",
  ]),
  phase: z.enum(["proposal", "generation", "repair"]),
  milestone: z.string().min(1),
  proposalAvailable: z.boolean(),
  resultAvailable: z.boolean(),
  actions: z.object({
    editSelection: z.boolean(),
    confirmSelection: z.boolean(),
    adoptResult: z.boolean(),
  }),
  selectionRevision: revision.nullable(),
  outcome: z
    .object({
      code: z.string().min(1),
      message: z.string().min(1),
      severity: z.enum(["info", "error"]),
    })
    .nullable(),
});

export type AgentRun = z.infer<typeof agentRunSchema>;
