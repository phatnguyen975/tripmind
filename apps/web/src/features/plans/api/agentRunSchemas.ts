import { z } from "zod";
import {
  draftSchema,
  evaluationSchema,
  localDate,
  placeRef,
  revision,
} from "./planningSchemas";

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

export const agentSelectionSchema = z.object({
  selectionRevision: revision,
  pinnedPlaceIds: z.array(z.string().min(1)),
  removedPlaceIds: z.array(z.string().min(1)),
  confirmed: z.boolean(),
});

const candidate = z.object({
  place: placeRef,
  scores: z.array(
    z.object({
      participantId: z.uuid(),
      score: z.number().min(0).max(10),
      rationale: z.string().min(1),
    }),
  ),
});

const proposalFields = z.object({
  runId: z.uuid(),
  inputRevision: revision,
  release: z.object({ version: z.string().min(1) }),
  /** The language the rationales are written in. */
  language: z.enum(["vi", "en"]),
  candidates: z.array(candidate).max(12),
  dayFrame: z.array(
    z.object({
      date: localDate,
      period: z.enum(["morning", "afternoon", "evening", "night"]),
      placeIds: z.array(z.string().min(1)),
    }),
  ),
});

// Only a complete proposal carries a saved selection.
export const agentProposalSchema = z.discriminatedUnion("kind", [
  proposalFields.extend({
    kind: z.literal("complete"),
    selection: agentSelectionSchema,
  }),
  proposalFields.extend({ kind: z.literal("partial"), selection: z.null() }),
]);

const spending = evaluationSchema.pick({
  participants: true,
  stops: true,
  totalVnd: true,
});

const { violations, warnings } = evaluationSchema.shape;

// The run's own check, not an evaluation for Save. Spending is present only
// when both mandatory checks finished.
const resultValidation = z.discriminatedUnion("state", [
  z.object({
    state: z.literal("valid"),
    spending,
    violations: violations.max(0),
    warnings,
  }),
  z.object({
    state: z.literal("invalid"),
    spending,
    violations: violations.min(1),
    warnings,
  }),
  z.object({
    state: z.literal("unchecked"),
    spending: z.null(),
    violations,
    warnings,
  }),
]);

export const agentResultSchema = z.object({
  runId: z.uuid(),
  resultRevision: revision,
  inputRevision: revision,
  selectionRevision: revision,
  appliedDraftRevision: revision.nullable(),
  release: z.object({ version: z.string().min(1) }),
  itinerary: draftSchema.shape.itinerary.max(7),
  validation: resultValidation,
});

export type AgentResult = z.infer<typeof agentResultSchema>;
export type AgentSelection = z.infer<typeof agentSelectionSchema>;
export type AgentProposal = z.infer<typeof agentProposalSchema>;
