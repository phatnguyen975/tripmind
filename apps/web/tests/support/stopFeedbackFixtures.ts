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
