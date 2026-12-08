import { http, HttpResponse } from "msw";
import { server } from "./server.ts";

export const api = "http://127.0.0.1:8080";
export const saigonWeekend = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
export const noBudgetGroup = "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57";

export type Role = "member" | "business" | "administrator";

export function problem(type: string, status: number, extra = {}) {
  return HttpResponse.json(
    {
      type: `urn:tripmind:problem:${type}`,
      title: "Problem",
      status,
      detail: "Problem",
      ...extra,
    },
    { status },
  );
}

/** Restores a session for the account, or none when `role` is null. */
export function serveSession(
  role: Role | null,
  account: { id?: string; displayName?: string } = {},
) {
  server.use(
    http.post(`${api}/accounts/session/renewal`, () =>
      role === null
        ? problem("renewal-rejected", 401)
        : HttpResponse.json({
            outcome: "signedIn",
            accessToken: "test",
            expiresIn: 3600,
            account: {
              id: account.id ?? "member-1",
              role,
              displayName: account.displayName ?? "Linh",
              avatarUrl: null,
            },
          }),
    ),
  );
}

export interface SessionSummary {
  sessionId: string;
  mode: "manual";
  scope: "individual" | "group";
  group: { groupId: string; name: string } | null;
  startDate: string;
  endDate: string;
  updatedAt: string;
}

export function draft(
  index: number,
  overrides: Partial<SessionSummary> = {},
): SessionSummary {
  const suffix = String(index).padStart(12, "0");
  return {
    sessionId: `3a5c7e9b-1d2f-4a6b-8c0e-${suffix}`,
    mode: "manual",
    scope: "individual",
    group: null,
    startDate: "2026-12-12",
    endDate: "2026-12-13",
    updatedAt: "2026-12-07T03:00:00Z",
    ...overrides,
  };
}

/** Serves the open-session list as one page. */
export function serveDrafts(items: SessionSummary[]) {
  server.use(
    http.get(`${api}/planning-sessions`, () =>
      HttpResponse.json({ items, nextCursor: null }),
    ),
  );
}

export interface GroupFixture {
  groupId: string;
  name: string;
  groupBudgetVnd: number | null;
}

export const plannerGroups: GroupFixture[] = [
  { groupId: saigonWeekend, name: "Saigon Weekend", groupBudgetVnd: 3000000 },
  { groupId: noBudgetGroup, name: "Chưa có ngân sách", groupBudgetVnd: null },
];

/** Serves the requester's groups and each group's details. */
export function serveGroups(groups: GroupFixture[] = plannerGroups) {
  server.use(
    http.get(`${api}/groups`, () =>
      HttpResponse.json({
        items: groups.map(({ groupId, name }) => ({
          groupId,
          name,
          isOrganizer: true,
          memberCount: 3,
        })),
        nextCursor: null,
      }),
    ),
    http.get(`${api}/groups/:id`, ({ params }) => {
      const group = groups.find((item) => item.groupId === params.id);
      if (!group) return problem("group-not-found", 404);
      return HttpResponse.json({
        groupId: group.groupId,
        name: group.name,
        isOrganizer: true,
        memberCount: 1,
        members: [
          {
            memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
            displayName: "Linh",
            isOrganizer: true,
            availableForTrips: true,
          },
        ],
        limits: {
          groupBudgetVnd: group.groupBudgetVnd,
          myCapVnd: null,
          effectiveCapVnd: null,
        },
      });
    }),
  );
}

// Planner fixtures follow the spec's cast and the hcm-r1 places, in the
// shapes of the planning contract.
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
  { nameVi: string; nameEn: string; indoorOutdoor: "indoor" | "outdoor" }
> = {
  p001: {
    nameVi: "Bảo tàng Chứng tích Chiến tranh",
    nameEn: "War Remnants Museum",
    indoorOutdoor: "indoor",
  },
  p002: {
    nameVi: "Bảo tàng Lịch sử Thành phố Hồ Chí Minh",
    nameEn: "Museum of Vietnamese History - Ho Chi Minh City",
    indoorOutdoor: "indoor",
  },
  p015: {
    nameVi: "Nhà thờ Đức Bà Sài Gòn",
    nameEn: "Saigon Notre-Dame Cathedral Basilica",
    indoorOutdoor: "outdoor",
  },
  p017: {
    nameVi: "Phố đi bộ Nguyễn Huệ",
    nameEn: "Nguyen Hue Walking Street",
    indoorOutdoor: "outdoor",
  },
};

export function placeRef(placeId: string, available = true) {
  return { placeId, ...plannerPlaces[placeId], available };
}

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
  { name: string; priceVnd: number; visitChargeRelation: string }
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
  "p015-m2": {
    name: "Gửi xe máy",
    priceVnd: 5000,
    visitChargeRelation: "addOn",
  },
};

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
      options: ids.map((optionId) => {
        const facts = optionFacts[optionId];
        if (facts === undefined) {
          throw new Error(`Add option ${optionId} to the planner fixtures`);
        }
        return { optionId, ...facts, available: true };
      }),
    })),
  };
}

export interface PlannerSessionFixture {
  scope?: "individual" | "group";
  state?: "open" | "saved" | "cancelled";
  inputRevision?: number;
  draftRevision?: number;
  days?: { date: string; opensAtMinute: number; closesAtMinute: number }[];
  /** Stops per itinerary date, in visit order. */
  itinerary?: Record<string, StopFixture[]>;
  participants?: string[];
  unavailable?: string[];
  violations?: { code: string; message: string; stopId?: string | null }[];
}

export const twoTripDays = [
  { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
  { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
];

/** A planning session body for Linh, individual unless `scope` says group. */
export function plannerSession({
  scope = "individual",
  state = "open",
  inputRevision = 1,
  draftRevision = 1,
  days = twoTripDays,
  itinerary = {},
  participants = scope === "group" ? [linh, minh, an] : [linh],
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
    mode: "manual",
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
        isCreator: id === linh,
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
