import { describe, expect, it } from "vitest";
import {
  adminAgentReport,
  adminManualReport,
  agentReportDetail,
  manualReportDetail,
} from "../../../../tests/support/stopFeedbackFixtures";
import {
  adminStopReport,
  adminStopReportDetail,
} from "./adminStopReportSchemas";

const evidence = agentReportDetail.runEvidence;
const [toolCall] = evidence.toolCalls;
const [repair] = evidence.repairs;
const [violation] = evidence.blockedViolations;

const acceptsSummary = (value: unknown) =>
  adminStopReport.safeParse(value).success;
const acceptsDetail = (value: unknown) =>
  adminStopReportDetail.safeParse(value).success;
const withEvidence = (changes: object) => ({
  ...agentReportDetail,
  runEvidence: { ...evidence, ...changes },
});

describe("administrator stop report summary", () => {
  it.each([
    ["a group Agent Mode", adminAgentReport],
    ["an individual Manual Mode", adminManualReport],
  ])("accepts %s report", (_, example) => {
    expect(adminStopReport.safeParse(example).data).toEqual(example);
  });

  it.each(Object.keys(adminAgentReport))(
    "rejects a report without %s",
    (field) => {
      const incomplete: Record<string, unknown> = { ...adminAgentReport };
      delete incomplete[field];

      expect(acceptsSummary(adminAgentReport)).toBe(true);
      expect(acceptsSummary(incomplete)).toBe(false);
    },
  );

  it.each([
    ["an extra field", { email: "linh@example.com" }],
    [
      "an extra reporter field",
      {
        reporter: {
          ...adminAgentReport.reporter,
          email: "linh@example.com",
        },
      },
    ],
    ["an unsupported mode", { mode: "auto" }],
  ])("rejects a report with %s", (_, changes) => {
    expect(acceptsSummary(adminAgentReport)).toBe(true);
    expect(acceptsSummary({ ...adminAgentReport, ...changes })).toBe(false);
  });
});

describe("administrator stop report detail", () => {
  it.each([
    ["an Agent Mode", agentReportDetail],
    ["a Manual Mode", manualReportDetail],
  ])("accepts %s detail", (_, example) => {
    expect(adminStopReportDetail.safeParse(example).data).toEqual(example);
  });

  it("accepts the values the contract leaves open or unrecorded", () => {
    const detail = withEvidence({
      status: "a_later_status",
      toolCalls: [
        {
          ...toolCall,
          tool: null,
          origin: null,
          argumentsValid: null,
          durationMs: null,
        },
      ],
      repairs: [{ ...repair, durationMs: null }],
      blockedViolations: [
        {
          ...violation,
          eventNo: null,
          date: null,
          placeId: null,
          stopId: null,
        },
      ],
    });

    expect(adminStopReportDetail.safeParse(detail).data).toEqual(detail);
  });

  it.each([
    ["an unknown tool", { toolCalls: [{ ...toolCall, tool: "send_email" }] }],
    ["an unknown origin", { toolCalls: [{ ...toolCall, origin: "user" }] }],
    ["an unknown outcome", { toolCalls: [{ ...toolCall, outcome: "done" }] }],
    ["an unknown repair outcome", { repairs: [{ ...repair, outcome: "ok" }] }],
    ["a negative tool attempt count", { toolAttemptCount: -1 }],
    ["a negative repair round count", { repairRoundsUsed: -1 }],
    ["a negative processing time", { processingMs: -1 }],
    ["a negative duration", { toolCalls: [{ ...toolCall, durationMs: -1 }] }],
    ["a raw model response", { response: "..." }],
    ["a raw tool argument", { toolCalls: [{ ...toolCall, arguments: {} }] }],
  ])("rejects evidence with %s", (_, changes) => {
    expect(acceptsDetail(agentReportDetail)).toBe(true);
    expect(acceptsDetail(withEvidence(changes))).toBe(false);
  });

  it.each([
    [
      "evidence without an originating run",
      { ...agentReportDetail, originatingRunId: null },
    ],
    [
      "an originating run without evidence",
      { ...agentReportDetail, runEvidence: null },
    ],
  ])("rejects %s", (_, detail) => {
    expect(acceptsDetail(agentReportDetail)).toBe(true);
    expect(acceptsDetail(detail)).toBe(false);
  });
});
