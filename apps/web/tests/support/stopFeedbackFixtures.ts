// The examples of the Stop Feedback contract, copied as published.

const stop = {
  stopId: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
  dayDate: "2027-01-01",
  startMinute: 540,
  endMinute: 630,
  place: {
    placeId: "p015",
    nameVi: "Nhà thờ Đức Bà Sài Gòn",
    nameEn: "Saigon Notre-Dame Cathedral Basilica",
    indoorOutdoor: "outdoor",
    available: true,
  },
};

const reporter = {
  memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
  displayName: "Linh",
};

/** `GET /stop-reports`: an individual Manual Mode report. */
export const individualManualReport = {
  reportId: "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e",
  scheduleId: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
  revision: 1,
  isCurrentRevision: true,
  mode: "manual",
  scope: "individual",
  group: null,
  stop,
  reason: "closed",
  reporter,
  isOwnReport: true,
  reportedAt: "2026-12-18T03:15:00Z",
};

/** `GET /schedules/{scheduleId}/stop-reports`: a group Agent Mode report. */
export const groupAgentReport = {
  ...individualManualReport,
  revision: 2,
  mode: "agent",
  scope: "group",
  group: {
    groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
    name: "Saigon Weekend",
  },
  reason: "wrong_price",
};

const adminReporter = {
  accountId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
  displayName: "Linh",
};

const originatingRunId = "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d";

/** `GET /admin/stop-reports`: a group Agent Mode report. */
export const adminAgentReport = {
  reportId: "8e1c4a90-2d3f-4b7a-9c5e-1f8a2b3c4d5e",
  scheduleId: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
  revision: 2,
  isCurrentRevision: true,
  mode: "agent",
  scope: "group",
  group: {
    groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
    name: "Saigon Weekend",
  },
  stop,
  reason: "too_far",
  reporter: adminReporter,
  reportedAt: "2026-12-18T03:15:00Z",
  originatingRunId,
};

/** An individual Manual Mode report, which no agent run produced. */
export const adminManualReport = {
  ...adminAgentReport,
  reportId: "2b7d9f1a-4c6e-4a8b-9d1f-3e5a7c9b1d35",
  revision: 1,
  mode: "manual",
  scope: "individual",
  group: null,
  originatingRunId: null,
};

/** `GET /admin/stop-reports/{reportId}`: the Agent Mode example. */
export const agentReportDetail = {
  ...adminAgentReport,
  runEvidence: {
    runId: originatingRunId,
    status: "completed",
    toolAttemptCount: 7,
    repairRoundsUsed: 1,
    processingMs: 18420,
    toolCalls: [
      {
        eventNo: 8,
        stageRevision: 2,
        tool: "validate_plan",
        origin: "backend",
        argumentsValid: true,
        outcome: "succeeded",
        recordedAt: "2026-12-17T09:12:04Z",
        durationMs: 18,
      },
    ],
    repairs: [
      {
        eventNo: 9,
        stageRevision: 3,
        round: 1,
        outcome: "succeeded",
        recordedAt: "2026-12-17T09:12:10Z",
        durationMs: 3150,
      },
    ],
    blockedViolations: [
      {
        eventNo: 8,
        code: "outdoorRain",
        date: "2027-01-01",
        placeId: "p015",
        stopId: null,
      },
    ],
  },
};

export const manualReportDetail = {
  ...adminManualReport,
  runEvidence: null,
};
