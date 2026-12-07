// FEAT-004 prototype fixtures. Place names, hours and coordinates come from
// the FEAT-002 hcm-r1 display fixture. Indoor or outdoor classification,
// typical durations and travel minutes come from data/checked-data/hcm-r1.
// Visit charges and option relations are fixture values, because the reviewed
// price evidence is not stored in the repository (spec Section 9).

// Places offered by the prototype's place picker.
export const planningPlaceIds = [
  "p001",
  "p002",
  "p015",
  "p016",
  "p017",
  "p023",
  "p093",
  "p095",
];

// Facts the FEAT-002 fixture does not carry. defaultVisitVnd is null when the
// release establishes no default visit charge.
export const placeFacts = {
  p001: { indoorOutdoor: "indoor", typicalMin: 120, defaultVisitVnd: 60000 },
  p002: { indoorOutdoor: "indoor", typicalMin: 90, defaultVisitVnd: 60000 },
  p015: { indoorOutdoor: "outdoor", typicalMin: 30, defaultVisitVnd: 0 },
  p016: { indoorOutdoor: "outdoor", typicalMin: 30, defaultVisitVnd: 0 },
  p017: { indoorOutdoor: "outdoor", typicalMin: 60, defaultVisitVnd: 0 },
  p023: { indoorOutdoor: "outdoor", typicalMin: 180, defaultVisitVnd: null },
  p093: { indoorOutdoor: "indoor", typicalMin: 60, defaultVisitVnd: 0 },
  p095: { indoorOutdoor: "indoor", typicalMin: 45, defaultVisitVnd: 0 },
};

// Option relations to the visit charge: coversVisit, addOn or unresolved.
// p001-d1 is a fixture option, as in the spec's acceptance fixtures.
export const optionRelations = {
  "p001-m1": "coversVisit",
  "p001-m2": "coversVisit",
  "p001-m3": "coversVisit",
  "p001-d1": "addOn",
  "p002-m1": "coversVisit",
  "p002-m2": "coversVisit",
  "p002-m3": "coversVisit",
  "p015-m1": "coversVisit",
  "p015-m2": "addOn",
  "p016-m1": "coversVisit",
  "p017-m1": "coversVisit",
  "p023-m1": "coversVisit",
  "p023-m2": "coversVisit",
  "p023-m3": "addOn",
  "p023-m4": "unresolved",
  "p023-m5": "coversVisit",
  "p023-m6": "unresolved",
  "p093-m1": "addOn",
  "p093-m2": "addOn",
  "p093-m3": "addOn",
  "p093-m4": "addOn",
  "p095-m1": "addOn",
  "p095-m2": "addOn",
  "p095-m3": "addOn",
};
export const fixtureOptions = [
  {
    id: "p001-d1",
    placeId: "p001",
    name: "Nước suối (fixture)",
    kind: "drink",
    priceVnd: 25000,
  },
];

// Directed motorbike minutes from data/checked-data/hcm-r1/travel_time_matrix.json,
// rows and columns in planningPlaceIds order.
export const travelMinutes = [
  [0, 8, 7, 7, 8, 66, 7, 6],
  [9, 0, 7, 7, 8, 67, 9, 9],
  [6, 7, 0, 6, 7, 66, 7, 7],
  [8, 8, 6, 0, 5, 67, 8, 8],
  [8, 9, 7, 7, 0, 68, 10, 9],
  [67, 68, 67, 68, 69, 0, 65, 65],
  [7, 9, 7, 8, 9, 63, 0, 5],
  [6, 9, 8, 8, 9, 63, 5, 0],
];

// Public holidays from data/vn-public-holidays, limited to the dates the
// replay uses. Coverage ends with 2027; 2028 has no calendar release.
export const holidays = { "2026-12-12": false, "2027-01-01": true };
export const calendarYears = [2026, 2027];
// Verified holiday exceptions (fixture): p002 closed, p001 08:00-12:00.
export const holidayHours = {
  "2027-01-01": { p002: [], p001: [[480, 720]] },
};

const LINH = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";
const MINH = "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13";
const AN = "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57";
const BAO = "e9b1d3f5-7a9c-4b1e-8d3f-5a7c9e1b3d79";
export const ids = { LINH, MINH, AN, BAO };
export const SAIGON = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
export const NOBUDGET = "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20";

export const seed = {
  clock: "2026-12-08T03:00:00Z",
  release: "hcm-r1",
  forecast: "dry",
  mode: "normal",
  latency: 120,
  accounts: {
    [LINH]: { name: "Linh", role: "member", status: "active" },
    [MINH]: { name: "Minh", role: "member", status: "active" },
    [AN]: { name: "An", role: "member", status: "active" },
    [BAO]: { name: "Bảo", role: "member", status: "active" },
    biz: { name: "Cà phê Mẫu", role: "business", status: "active" },
  },
  groups: {
    [SAIGON]: {
      name: "Saigon Weekend",
      organizer: LINH,
      budgetVnd: 3000000,
      members: [
        { id: LINH, capVnd: null },
        { id: MINH, capVnd: null },
        { id: AN, capVnd: null },
      ],
    },
    [NOBUDGET]: {
      name: "Chưa có ngân sách",
      organizer: MINH,
      budgetVnd: null,
      members: [{ id: MINH, capVnd: null }],
    },
  },
  sessions: [
    {
      sessionId: "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13",
      creator: LINH,
      mode: "manual",
      state: "open",
      scheduleId: null,
      createdAt: "2026-12-07T08:00:00Z",
      updatedAt: "2026-12-07T08:20:00Z",
      inputRevision: 1,
      draftRevision: 3,
      groupId: null,
      days: [
        { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
        { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
      ],
      startingPlaceId: "p017",
      individualBudgetVnd: 1000000,
      participantIds: [LINH],
      itinerary: [
        {
          date: "2026-12-12",
          stops: [
            {
              stopId: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
              placeId: "p001",
              startMinute: 485,
              endMinute: 570,
              selections: [{ participantId: LINH, optionIds: ["p001-d1"] }],
            },
            {
              stopId: "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46",
              placeId: "p002",
              startMinute: 575,
              endMinute: 680,
              selections: [],
            },
          ],
        },
      ],
    },
  ],
  schedules: [
    {
      scheduleId: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
      sessionId: "1c3e5a7b-9d1f-4b3c-8e5a-7b9d1f3c5e60",
      creator: MINH,
      mode: "manual",
      groupId: SAIGON,
      savedAt: "2026-12-07T09:10:00Z",
      release: "hcm-r1",
      days: [{ date: "2026-12-19", opensAtMinute: 960, closesAtMinute: 1320 }],
      startingPlaceId: "p017",
      participants: [
        { participantId: LINH, estimateVnd: 118000 },
        { participantId: MINH, estimateVnd: 188000 },
        { participantId: AN, estimateVnd: 118000 },
      ],
      itinerary: [
        {
          date: "2026-12-19",
          stops: [
            {
              stopId: "2a4c6e8b-0d2f-4a6c-9e8b-1d3f5a7c9e02",
              placeId: "p093",
              startMinute: 1020,
              endMinute: 1080,
              selections: [
                { participantId: LINH, optionIds: ["p093-m1", "p093-m4"] },
                { participantId: MINH, optionIds: ["p093-m2", "p093-m4"] },
                { participantId: AN, optionIds: ["p093-m1", "p093-m4"] },
              ],
            },
            {
              stopId: "4c6e8a0d-2f4b-4c8e-8a0d-3f5b7d9f1b24",
              placeId: "p017",
              startMinute: 1095,
              endMinute: 1200,
              selections: [],
            },
          ],
        },
      ],
      budgetAtAcceptanceVnd: 3000000,
      warnings: [],
    },
  ],
};
