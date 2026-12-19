import { z } from "zod";
import {
  groupRef,
  planningMode,
  reportPage,
  reportReason,
  revision,
  stopReportStop,
  tripScope,
} from "./stopReportSchemas";

// Unlike the traveler schemas, the report, its reporter and its run evidence
// are strict: a body that carries more there, such as an email address or a
// raw model response, is refused rather than trimmed. The stop, group and page
// shapes are shared with the traveler schemas and drop unknown fields.

const count = z.number().int().nonnegative();
const ordinal = z.number().int().positive();
const instant = z.iso.datetime({ offset: true });
const attemptOutcome = z.enum([
  "reserved",
  "succeeded",
  "rejected",
  "interrupted",
  "failed",
]);

const summaryShape = {
  reportId: z.uuid(),
  scheduleId: z.uuid(),
  revision,
  isCurrentRevision: z.boolean(),
  mode: planningMode,
  scope: tripScope,
  group: groupRef.nullable(),
  stop: stopReportStop,
  reason: reportReason,
  reporter: z.strictObject({
    accountId: z.uuid(),
    displayName: z.string().min(1),
  }),
  reportedAt: instant,
  originatingRunId: z.uuid().nullable(),
};

const toolCall = z.strictObject({
  eventNo: ordinal,
  stageRevision: ordinal,
  tool: z
    .enum([
      "get_profile",
      "search_places",
      "get_menu",
      "get_travel_time",
      "get_weather",
      "compute_cost",
      "validate_plan",
    ])
    .nullable(),
  origin: z.enum(["model", "backend"]).nullable(),
  argumentsValid: z.boolean().nullable(),
  outcome: attemptOutcome,
  recordedAt: instant,
  durationMs: count.nullable(),
});

const repairRound = z.strictObject({
  eventNo: ordinal,
  stageRevision: ordinal,
  round: ordinal,
  outcome: attemptOutcome,
  recordedAt: instant,
  durationMs: count.nullable(),
});

const blockedViolation = z.strictObject({
  eventNo: ordinal.nullable(),
  code: z.string().min(1),
  date: z.iso.date().nullable(),
  placeId: z
    .string()
    .regex(/^[a-z0-9][a-z0-9_-]{0,31}$/)
    .nullable(),
  stopId: z.uuid().nullable(),
});

const agentRunEvidence = z.strictObject({
  runId: z.uuid(),
  // The contract leaves the status open.
  status: z.string().min(1),
  toolAttemptCount: count,
  repairRoundsUsed: count,
  processingMs: count,
  toolCalls: z.array(toolCall),
  repairs: z.array(repairRound),
  blockedViolations: z.array(blockedViolation),
});

export const adminStopReport = z.strictObject(summaryShape);

export const adminStopReportDetail = z
  .strictObject({ ...summaryShape, runEvidence: agentRunEvidence.nullable() })
  .refine(
    (detail) =>
      (detail.originatingRunId === null) === (detail.runEvidence === null),
    {
      path: ["runEvidence"],
      message: "Run evidence must accompany an originating run, and only one",
    },
  );

export const adminStopReportPage = reportPage(adminStopReport);

export type AdminStopReport = z.infer<typeof adminStopReport>;
export type AdminStopReportDetail = z.infer<typeof adminStopReportDetail>;
export type AdminStopReportPage = z.infer<typeof adminStopReportPage>;
export type AgentRunEvidence = z.infer<typeof agentRunEvidence>;
export type ToolCall = z.infer<typeof toolCall>;
export type AttemptOutcome = z.infer<typeof attemptOutcome>;
