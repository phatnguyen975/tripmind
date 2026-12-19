import { http, HttpResponse } from "msw";
import {
  plannerSession,
  saigonWeekend,
  stopUuid,
  type PlannerSessionFixture,
  type StopFixture,
} from "./plannerFixtures.ts";
import { server } from "./server.ts";

export * from "./plannerFixtures.ts";
export * from "./evaluationFixtures.ts";

export const api = "http://127.0.0.1:8080";
export const noBudgetGroup = "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57";

export type Role = "member" | "business" | "administrator" | "admin";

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
  mode: "manual" | "agent";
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

export interface DraftBody {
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

/**
 * Serves the session and stores each draft as the server would: a new stop,
 * or a stop whose place changed, gets a new identity and no selections.
 */
export function serveDraftWrites(initial: PlannerSessionFixture) {
  let state = initial;
  let issued = 0;
  const bodies: DraftBody[] = [];
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(plannerSession(state)),
    ),
    http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
      const body = (await request.json()) as DraftBody;
      bodies.push(body);
      const before = new Map(
        Object.values(state.itinerary ?? {})
          .flat()
          .map((stop) => [stop.stopId, stop.placeId]),
      );
      const itinerary: Record<string, StopFixture[]> = {};
      for (const day of body.itinerary) {
        itinerary[day.date] = day.stops.map((stop) => {
          const kept =
            stop.stopId !== undefined &&
            before.get(stop.stopId) === stop.placeId;
          return {
            stopId: kept ? stop.stopId! : stopUuid(++issued),
            placeId: stop.placeId,
            startMinute: stop.startMinute,
            endMinute: stop.endMinute,
            selections: kept
              ? Object.fromEntries(
                  stop.selections.map((item) => [
                    item.participantId,
                    item.optionIds,
                  ]),
                )
              : {},
          };
        });
      }
      state = { ...state, draftRevision: body.draftRevision + 1, itinerary };
      return HttpResponse.json(plannerSession(state));
    }),
  );
  return bodies;
}
