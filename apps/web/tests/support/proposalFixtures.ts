import { plannerSession } from "./plannerFixtures.ts";

export const proposalRunId = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";

export interface Traveler {
  participantId: string;
  displayName: string;
}

const names = ["Linh", "Minh", "An"];

/** Up to 20 travelers of one group trip. */
export function travelers(count: number): Traveler[] {
  return Array.from({ length: count }, (_, index) => ({
    participantId: `4f6d2a1b-8c3e-4e7a-b1d2-${String(index + 1).padStart(12, "0")}`,
    displayName: names[index] ?? `Khách ${index + 1}`,
  }));
}

/** An Agent session with a run. `creator` is the traveler who plans, or none. */
export function proposalSession(
  people: Traveler[],
  creator: number | null = 0,
) {
  const session = plannerSession({
    mode: "agent",
    scope: "group",
    currentRunId: proposalRunId,
  });
  const template = session.evaluation!.participants[0]!;
  session.evaluation!.participants = people.map((person) => ({
    ...template,
    ...person,
  }));
  session.inputs.participants = people.map((person, index) => ({
    ...person,
    isCreator: index === creator,
  }));
  session.participantChoices = {
    eligibleMembers: people.map(({ participantId, displayName }, index) => ({
      memberId: participantId,
      displayName,
      isOrganizer: index === 0,
    })),
    unavailableMembers: [],
  };
  return session;
}

const places = [
  ["Bảo tàng Chứng tích Chiến tranh", "War Remnants Museum", "indoor"],
  ["Phố đi bộ Nguyễn Huệ", "Nguyen Hue Walking Street", "outdoor"],
] as const;

export const placeId = (index: number) =>
  `p${String(index + 1).padStart(3, "0")}`;

/** Candidate `index`; traveler `n` scores it `(index + n) % 11`. */
export function candidate(index: number, people: Traveler[]) {
  const [nameVi, nameEn, indoorOutdoor] = places[index] ?? [
    `Địa điểm ${index + 1}`,
    `Place ${index + 1}`,
    "indoor",
  ];
  return {
    place: {
      placeId: placeId(index),
      nameVi: nameVi as string,
      nameEn: nameEn as string,
      indoorOutdoor: indoorOutdoor as "indoor" | "outdoor",
      available: true,
    },
    scores: people.map(({ participantId, displayName }, person) => ({
      participantId,
      score: (index + person) % 11,
      rationale: `Hợp với ${displayName} vì ${nameVi}.`,
    })),
  };
}

export function proposal(
  people: Traveler[],
  {
    count = 8,
    kind = "complete",
  }: { count?: number; kind?: "complete" | "partial" } = {},
) {
  const candidates = Array.from({ length: count }, (_, index) =>
    candidate(index, people),
  );
  // Listed out of clock order: the screen keeps the proposal's order.
  const dayFrame = [
    { date: "2026-12-12", period: "morning", placeIds: [0, 1] },
    { date: "2026-12-12", period: "afternoon", placeIds: [2] },
    { date: "2026-12-13", period: "night", placeIds: [3] },
    { date: "2026-12-13", period: "evening", placeIds: [4] },
  ]
    .map((entry) => ({
      ...entry,
      placeIds: entry.placeIds.filter((index) => index < count).map(placeId),
    }))
    .filter((entry) => entry.placeIds.length > 0);
  return {
    runId: proposalRunId,
    inputRevision: 1,
    release: { version: "hcm-r1" },
    language: "vi",
    kind,
    candidates,
    dayFrame,
    selection:
      kind === "partial"
        ? null
        : {
            selectionRevision: 1,
            pinnedPlaceIds: [] as string[],
            removedPlaceIds: [] as string[],
            confirmed: false,
          },
  };
}

/** A run whose proposal can be read. */
export function proposalRun(overrides: Record<string, unknown> = {}) {
  return {
    runId: proposalRunId,
    inputRevision: 1,
    progressRevision: 3,
    state: "awaitingConfirmation",
    phase: "proposal",
    milestone: "finished",
    proposalAvailable: true,
    resultAvailable: false,
    actions: {
      editSelection: true,
      confirmSelection: true,
      adoptResult: false,
    },
    selectionRevision: 1,
    outcome: null,
    ...overrides,
  };
}

export const shortfallOutcome = {
  code: "candidateShortfall",
  message: "Chỉ có 3 địa điểm đủ giờ mở cửa và chi phí đã kiểm chứng.",
  severity: "info",
};

const resultStop = (
  number: number,
  placeIndex: number,
  startMinute: number,
  people: Traveler[],
) => ({
  stopId: `7a000000-0000-4000-8000-${String(number).padStart(12, "0")}`,
  place: candidate(placeIndex, people).place,
  startMinute,
  endMinute: startMinute + 60,
  selections: people.map(({ participantId }) => ({
    participantId,
    options: [
      {
        optionId: "o001",
        name: "Vé vào cổng",
        quantity: 1,
        priceVnd: 40000,
        visitChargeRelation: "coversVisit",
        available: true,
      },
    ],
  })),
});

export const resultViolation = "Vượt ngân sách của chuyến đi.";
export const resultWarning = "Chưa có dự báo thời tiết cho ngày này.";

/**
 * The result of a run: two days of stops with the run's own check. `state` is
 * the validation state; `first` is the start of the first stop.
 */
export function agentResult(
  people: Traveler[],
  {
    state = "valid",
    resultRevision = 6,
    // Only an applied or adopted result has one.
    appliedDraftRevision = state === "valid" ? 2 : null,
    first = 540,
  }: {
    state?: "valid" | "invalid" | "unchecked";
    resultRevision?: number;
    appliedDraftRevision?: number | null;
    first?: number;
  } = {},
) {
  const itinerary = [
    {
      date: "2026-12-12",
      stops: [
        resultStop(1, 0, first, people),
        resultStop(2, 1, first + 120, people),
      ],
    },
    { date: "2026-12-13", stops: [resultStop(3, 2, 600, people)] },
  ];
  const stops = itinerary.flatMap((day) => day.stops);
  const spending = {
    participants: people.map((person) => ({
      ...person,
      estimateVnd: 120000,
      complete: true,
      exceedsApplicableCap: false,
    })),
    stops: stops.map(({ stopId }) => ({
      stopId,
      costs: people.map(({ participantId }) => ({
        participantId,
        visitChargeVnd: 40000,
        addOnsVnd: 0,
        totalVnd: 40000,
      })),
    })),
    totalVnd: 120000 * people.length,
  };
  return {
    runId: proposalRunId,
    resultRevision,
    inputRevision: 1,
    selectionRevision: 1,
    appliedDraftRevision,
    release: { version: "hcm-r1" },
    itinerary,
    validation: {
      state,
      spending: state === "unchecked" ? null : spending,
      violations:
        state === "invalid"
          ? [
              {
                code: "overBudget",
                message: resultViolation,
                stopId: stops[0]!.stopId,
              },
            ]
          : [],
      warnings: [
        {
          code: "forecastMissing",
          message: resultWarning,
          date: "2026-12-13",
          civilDate: null,
          stopId: null,
        },
      ],
    },
  };
}

/** The session that an adoption answers: the result's stops as the draft. */
export function adoptedSession(
  people: Traveler[],
  draftRevision: number,
  result = agentResult(people, { state: "invalid" }),
) {
  return {
    ...proposalSession(people),
    draft: { draftRevision, itinerary: result.itinerary },
  };
}
