import type { Page, Route } from "@playwright/test";
import {
  an,
  linh,
  minh,
  placeRef,
  placeSummary,
  plannedPlace,
  plannerSession,
  plannerSessionId,
  selectedOptions,
  stopUuid,
} from "../../support/plannerFixtures.ts";

export const saigonWeekend = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
export const noBudgetGroup = "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57";

export interface DraftSummary {
  sessionId: string;
  mode: "manual";
  scope: "individual" | "group";
  group: { groupId: string; name: string } | null;
  startDate: string;
  endDate: string;
  updatedAt: string;
}

export function draft(index: number, overrides: Partial<DraftSummary> = {}) {
  return {
    sessionId: `3a5c7e9b-1d2f-4a6b-8c0e-${String(index).padStart(12, "0")}`,
    mode: "manual" as const,
    scope: "individual" as const,
    group: null,
    startDate: "2026-12-12",
    endDate: "2026-12-13",
    updatedAt: "2026-12-07T03:00:00Z",
    ...overrides,
  };
}

export const groups = [
  { groupId: saigonWeekend, name: "Saigon Weekend", groupBudgetVnd: 3000000 },
  { groupId: noBudgetGroup, name: "Chưa có ngân sách", groupBudgetVnd: null },
];

export function problem(route: Route, type: string, status: number) {
  return route.fulfill({
    status,
    contentType: "application/problem+json",
    json: {
      type: `urn:tripmind:problem:${type}`,
      title: "Problem",
      status,
      detail: "Problem",
    },
  });
}

/** Serves an active member's open drafts and groups with their budgets. */
export async function mockPlanner(
  page: Page,
  { drafts = [] as DraftSummary[], memberGroups = groups } = {},
) {
  await page.route("**/accounts/session/renewal", (route) =>
    route.fulfill({
      json: {
        outcome: "signedIn",
        accessToken: "test",
        expiresIn: 3600,
        account: {
          id: "member-1",
          role: "member",
          displayName: "Linh",
          avatarUrl: null,
        },
      },
    }),
  );
  await page.route("**/planning-sessions?*", (route) =>
    route.fulfill({ json: { items: drafts, nextCursor: null } }),
  );
  await page.route("**/groups?*", (route) =>
    route.fulfill({
      json: {
        items: memberGroups.map(({ groupId, name }) => ({
          groupId,
          name,
          isOrganizer: true,
          memberCount: 3,
        })),
        nextCursor: null,
      },
    }),
  );
  await page.route(/\/groups\/[0-9a-f-]{36}$/, (route) => {
    // The group page itself is served by the dev server.
    if (route.request().resourceType() === "document") return route.fallback();
    const id = new URL(route.request().url()).pathname.split("/").pop();
    const group = memberGroups.find((item) => item.groupId === id);
    if (!group) return problem(route, "group-not-found", 404);
    return route.fulfill({
      json: {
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
      },
    });
  });
}

export const sessionId = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";

/** Serves place search with Ben Thanh Market and records start bodies. */
export async function mockStart(page: Page) {
  const bodies: unknown[] = [];
  await page.route("**/places?*", (route) =>
    route.fulfill({
      json: {
        release: { version: "hcm-r1" },
        items: [
          {
            id: "p017",
            nameVi: "Chợ Bến Thành",
            nameEn: "Ben Thanh Market",
            type: { code: "market", labelVi: "Chợ" },
            district: "Quận 1",
            priceLevel: 1,
            primaryImage: null,
          },
        ],
        nextCursor: null,
      },
    }),
  );
  await page.route("**/planning-sessions", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    bodies.push(route.request().postDataJSON());
    return route.fulfill({
      status: 201,
      json: { sessionId, state: "open", evaluationStatus: "available" },
    });
  });
  return bodies;
}

export { an, linh, minh, plannerSession, plannerSessionId };

interface DraftRequest {
  draftRevision: number;
  itinerary: {
    date: string;
    stops: {
      stopId?: string;
      placeId: string;
      startMinute: number;
      endMinute: number;
      selections: { participantId: string; optionIds: string[] }[];
    }[];
  }[];
}

/** Serves place details, each with a 90-minute typical duration. */
export async function mockPlaceDetails(page: Page) {
  await page.route(/\/places\/p\d+$/, (route) => {
    // A place page itself is served by the dev server.
    if (route.request().resourceType() === "document") return route.fallback();
    const id = new URL(route.request().url()).pathname.split("/").pop()!;
    return route.fulfill({ json: plannedPlace(id, 90) });
  });
}

/**
 * Serves the place picker: search lists Ben Thanh Market and the War
 * Remnants Museum, and their details give a typical duration.
 */
export async function mockPlacePicker(page: Page) {
  const places = ["p079", "p001"];
  await page.route("**/places?*", (route) =>
    route.fulfill({
      json: {
        release: { version: "hcm-r1" },
        items: places.map(placeSummary),
        nextCursor: null,
      },
    }),
  );
  await mockPlaceDetails(page);
}

interface ParticipantsRequest {
  inputRevision: number;
  participantIds?: string[];
}

/**
 * Serves one planning session for any session address and stores each
 * draft and participant change it receives, answering with the session at
 * the next revision.
 */
export async function mockSession(
  page: Page,
  body: ReturnType<typeof plannerSession> = plannerSession(),
) {
  let current = body;
  const drafts: DraftRequest[] = [];
  const participantChanges: ParticipantsRequest[] = [];
  await page.route(/\/planning-sessions\/[0-9a-f-]{36}$/, (route) => {
    const method = route.request().method();
    if (method === "GET") return route.fulfill({ json: current });
    if (method !== "PATCH") return route.fallback();
    const request = route.request().postDataJSON() as ParticipantsRequest;
    if (!request.participantIds) return route.fallback();
    participantChanges.push(request);
    const members = [
      ...(current.participantChoices?.eligibleMembers ?? []),
      ...(current.participantChoices?.unavailableMembers ?? []),
    ];
    current = {
      ...current,
      inputRevision: request.inputRevision + 1,
      inputs: {
        ...current.inputs,
        participants: request.participantIds.map((participantId) => ({
          participantId,
          displayName: members.find((item) => item.memberId === participantId)!
            .displayName,
          isCreator: current.inputs.participants.some(
            (item) => item.participantId === participantId && item.isCreator,
          ),
        })),
      },
      draft: {
        ...current.draft,
        draftRevision: current.draft.draftRevision + 1,
      },
    };
    return route.fulfill({ json: current });
  });
  let issued = 0;
  await page.route(/\/planning-sessions\/[0-9a-f-]{36}\/draft$/, (route) => {
    const request = route.request().postDataJSON() as DraftRequest;
    drafts.push(request);
    const stops = current.draft.itinerary.flatMap((day) => day.stops);
    // A new stop, or a stop whose place changed, gets a new identity.
    // A new stop, or a stop whose place changed, gets a new identity and no
    // selections; any other stop keeps the selections it was sent with.
    const stored = (
      stop: DraftRequest["itinerary"][number]["stops"][number],
    ) => {
      const kept = stops.find(
        (item) =>
          item.stopId === stop.stopId && item.place.placeId === stop.placeId,
      );
      if (!kept) {
        return {
          stopId: stopUuid(++issued),
          place: placeRef(stop.placeId),
          selections: [],
        };
      }
      return {
        ...kept,
        selections: stop.selections.map(({ participantId, optionIds }) => ({
          participantId,
          options: selectedOptions(optionIds),
        })),
      };
    };
    current = {
      ...current,
      updatedAt: "2026-12-07T03:05:00.000Z",
      draft: {
        draftRevision: request.draftRevision + 1,
        itinerary: request.itinerary.map((day) => ({
          date: day.date,
          stops: day.stops.map((stop) => ({
            ...stored(stop),
            startMinute: stop.startMinute,
            endMinute: stop.endMinute,
          })),
        })),
      },
    };
    return route.fulfill({ json: current });
  });
  return { drafts, participantChanges };
}
