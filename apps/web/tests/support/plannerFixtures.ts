// Planner fixtures in the shapes of the planning contract. This file imports
// no test server, so the browser tests can share it.
export const saigonWeekend = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";

// The fixtures follow the spec's cast and the hcm-r1 places.
export const plannerSessionId = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
export const linh = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";
export const minh = "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13";
export const an = "e1f3a5c7-9b2d-4e6f-8a0c-2d4f6a8c0e35";

const people: Record<string, string> = {
  [linh]: "Linh",
  [minh]: "Minh",
  [an]: "An",
};

const plannerPlaces: Record<
  string,
  {
    nameVi: string;
    nameEn: string;
    district: string;
    indoorOutdoor: "indoor" | "outdoor";
  }
> = {
  p001: {
    nameVi: "Bảo tàng Chứng tích Chiến tranh",
    nameEn: "War Remnants Museum",
    district: "Quận 3",
    indoorOutdoor: "indoor",
  },
  p002: {
    nameVi: "Bảo tàng Lịch sử Thành phố Hồ Chí Minh",
    nameEn: "Museum of Vietnamese History - Ho Chi Minh City",
    district: "Quận 1",
    indoorOutdoor: "indoor",
  },
  p015: {
    nameVi: "Nhà thờ Đức Bà Sài Gòn",
    nameEn: "Saigon Notre-Dame Cathedral Basilica",
    district: "Quận 1",
    indoorOutdoor: "outdoor",
  },
  p017: {
    nameVi: "Phố đi bộ Nguyễn Huệ",
    nameEn: "Nguyen Hue Walking Street",
    district: "Quận 1",
    indoorOutdoor: "outdoor",
  },
  p023: {
    nameVi: "Khu di tích Địa đạo Củ Chi - Bến Đình",
    nameEn: "Cu Chi Tunnels (Ben Dinh)",
    district: "Củ Chi",
    indoorOutdoor: "outdoor",
  },
  p079: {
    nameVi: "Chợ Bến Thành",
    nameEn: "Ben Thanh Market",
    district: "Quận 1",
    indoorOutdoor: "indoor",
  },
  p080: {
    nameVi: "Chợ đêm Bến Thành",
    nameEn: "Ben Thanh Night Market",
    district: "Quận 1",
    indoorOutdoor: "outdoor",
  },
};

export function placeRef(placeId: string, available = true) {
  const place = plannerPlaces[placeId];
  if (place === undefined) {
    throw new Error(`Add place ${placeId} to the planner fixtures`);
  }
  const { nameVi, nameEn, indoorOutdoor } = place;
  return { placeId, nameVi, nameEn, indoorOutdoor, available };
}

/** A place search item, as `GET /places` lists it. */
export function placeSummary(placeId: string) {
  const { nameVi, nameEn, district } = plannerPlaces[placeId]!;
  return {
    id: placeId,
    nameVi,
    nameEn,
    type: { code: "museum", labelVi: "Bảo tàng" },
    district,
    priceLevel: 1,
    primaryImage: null,
  };
}

/** A place's details; `typicalDurationMin` is left out when null. */
export function plannedPlace(
  placeId: string,
  typicalDurationMin: number | null,
) {
  const { nameVi, nameEn } = plannerPlaces[placeId]!;
  return {
    release: { version: "hcm-r1" },
    id: placeId,
    nameVi,
    nameEn,
    ...(typicalDurationMin === null ? {} : { typicalDurationMin }),
    pricedOptions: pricedOptions(placeId),
  };
}

/** A stop identity the server could issue, numbered for tests. */
export const stopUuid = (n: number) =>
  `c0ffee00-0000-4000-8000-${String(n).padStart(12, "0")}`;

export interface StopFixture {
  stopId: string;
  placeId: string;
  startMinute: number;
  endMinute: number;
  /** Option IDs selected for each participant. */
  selections?: Record<string, string[]>;
}

const optionFacts: Record<
  string,
  {
    name: string;
    priceVnd: number;
    visitChargeRelation: string;
    /** The option left the release: no longer in the place's details. */
    retired?: boolean;
  }
> = {
  "p001-d1": {
    name: "Nước suối (fixture)",
    priceVnd: 25000,
    visitChargeRelation: "addOn",
  },
  "p002-m1": {
    name: "Vé tham quan (người lớn)",
    priceVnd: 60000,
    visitChargeRelation: "coversVisit",
  },
  "p002-m2": {
    name: "Vé giảm 50% (người từ 60 tuổi, đối tượng chính sách)",
    priceVnd: 30000,
    visitChargeRelation: "coversVisit",
  },
  "p002-m3": {
    name: "Thuyết minh theo đoàn (fixture)",
    priceVnd: 200000,
    visitChargeRelation: "unresolved",
  },
  "p002-r1": {
    name: "Vé cũ (fixture)",
    priceVnd: 40000,
    visitChargeRelation: "coversVisit",
    retired: true,
  },
  "p015-m2": {
    name: "Gửi xe máy",
    priceVnd: 5000,
    visitChargeRelation: "addOn",
  },
};

/** The options of one participant's selection, as the session shows them. */
export function selectedOptions(optionIds: string[]) {
  return optionIds.map((optionId) => {
    const facts = optionFacts[optionId];
    if (facts === undefined) {
      throw new Error(`Add option ${optionId} to the planner fixtures`);
    }
    const { retired = false, ...shown } = facts;
    return { optionId, ...shown, available: !retired };
  });
}

/** The current priced options of a place, as its details list them. */
function pricedOptions(placeId: string) {
  return Object.entries(optionFacts)
    .filter(([id, facts]) => id.startsWith(`${placeId}-`) && !facts.retired)
    .map(([id, { name, priceVnd, visitChargeRelation }]) => ({
      id,
      name,
      kind: "ticket",
      priceVnd,
      visitChargeRelation,
    }));
}

function stopBody({
  stopId,
  placeId,
  startMinute,
  endMinute,
  selections = {},
}: StopFixture) {
  return {
    stopId,
    place: placeRef(placeId),
    startMinute,
    endMinute,
    selections: Object.entries(selections).map(([participantId, ids]) => ({
      participantId,
      options: selectedOptions(ids),
    })),
  };
}

export interface PlannerSessionFixture {
  mode?: "manual" | "agent";
  /** The run an Agent session resumes. */
  currentRunId?: string;
  scope?: "individual" | "group";
  state?: "open" | "saved" | "cancelled";
  inputRevision?: number;
  draftRevision?: number;
  days?: { date: string; opensAtMinute: number; closesAtMinute: number }[];
  /** Stops per itinerary date, in visit order. */
  itinerary?: Record<string, StopFixture[]>;
  participants?: string[];
  /** The participant who started the session; Linh unless set. */
  creator?: string;
  unavailable?: string[];
  violations?: { code: string; message: string; stopId?: string | null }[];
}

export const twoTripDays = [
  { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
  { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
];

/** A planning session body for Linh, individual unless `scope` says group. */
export function plannerSession({
  mode = "manual",
  currentRunId,
  scope = "individual",
  state = "open",
  inputRevision = 1,
  draftRevision = 1,
  days = twoTripDays,
  itinerary = {},
  participants = scope === "group" ? [linh, minh, an] : [linh],
  creator = linh,
  unavailable = [],
  violations = [],
}: PlannerSessionFixture = {}) {
  const evaluation =
    state === "open"
      ? {
          evaluatedAt: "2026-12-07T03:00:00Z",
          release: { version: "hcm-r1" },
          inputRevision,
          draftRevision,
          budget:
            scope === "group"
              ? { kind: "group", amountVnd: 3000000 }
              : { kind: "individual", amountVnd: 1000000 },
          participants: participants.map((id) => ({
            participantId: id,
            displayName: people[id],
            estimateVnd: 0,
            complete: true,
            exceedsApplicableCap: false,
          })),
          stops: Object.values(itinerary)
            .flat()
            .map(({ stopId }) => ({ stopId, costs: [] })),
          totalVnd: 0,
          violations: violations.map((item) => ({
            date: null,
            civilDate: null,
            stopId: null,
            participantId: null,
            optionId: null,
            ...item,
          })),
          warnings: [],
          saveable: violations.length === 0,
          estimateDigest: "e1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e",
        }
      : null;
  return {
    sessionId: plannerSessionId,
    mode,
    ...(currentRunId === undefined ? {} : { currentRunId }),
    state,
    scheduleId:
      state === "saved" ? "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e" : null,
    createdAt: "2026-12-07T02:55:00Z",
    updatedAt: "2026-12-07T03:00:00Z",
    inputRevision,
    inputs: {
      scope,
      group:
        scope === "group"
          ? { groupId: saigonWeekend, name: "Saigon Weekend" }
          : null,
      days,
      startingPlace: placeRef("p017"),
      individualBudgetVnd: scope === "group" ? null : 1000000,
      participants: participants.map((id) => ({
        participantId: id,
        displayName: people[id],
        isCreator: id === creator,
      })),
    },
    participantChoices:
      scope === "group"
        ? {
            eligibleMembers: [linh, minh, an]
              .filter((id) => !unavailable.includes(id))
              .map((id) => ({
                memberId: id,
                displayName: people[id],
                isOrganizer: id === linh,
              })),
            unavailableMembers: unavailable.map((id) => ({
              memberId: id,
              displayName: people[id],
            })),
          }
        : null,
    draft: {
      draftRevision,
      itinerary: Object.entries(itinerary).map(([date, stops]) => ({
        date,
        stops: stops.map(stopBody),
      })),
    },
    evaluationStatus: state === "open" ? "available" : "closed",
    evaluation,
  };
}
