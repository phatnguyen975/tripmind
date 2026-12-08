import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import {
  cancelPlanningSession,
  listMyGroupsWithBudgets,
  listPlanningSessions,
  searchStartingPlaces,
  startPlanningSession,
} from "./plansApi";

const api = "http://127.0.0.1:8080";
const sessionId = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
const groupId = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";

// A signed-in client, so a request that omits credentials is observable.
function client() {
  const sessionManager = createSessionManager({ baseUrl: api });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "member-token",
    expiresIn: 3600,
    account: {
      id: "member-1",
      role: "member",
      displayName: "Linh",
      avatarUrl: null,
    },
  });
  return createHttpClient({ baseUrl: api, sessionManager });
}

// A complete start response: the plans feature reads only what it needs and
// must accept every other field of the real body.
function planningSession(overrides: Record<string, unknown> = {}) {
  return {
    sessionId,
    mode: "manual",
    state: "open",
    scheduleId: null,
    createdAt: "2026-12-07T02:55:00Z",
    updatedAt: "2026-12-07T02:55:00Z",
    inputRevision: 1,
    inputs: { scope: "individual", days: [] },
    draft: { draftRevision: 1, itinerary: [] },
    evaluationStatus: "available",
    evaluation: { saveable: false, violations: [] },
    ...overrides,
  };
}

const twoDays = [
  { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
  { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
];

describe("plans API", () => {
  it("sends an individual start with its budget and yields the session", async () => {
    let body: unknown;
    server.use(
      http.post(`${api}/planning-sessions`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(planningSession(), { status: 201 });
      }),
    );
    const session = await startPlanningSession(
      client(),
      {
        scope: "individual",
        days: twoDays,
        startingPlaceId: "p017",
        individualBudgetVnd: 1000000,
      },
      "vi",
    );
    expect(body).toEqual({
      scope: "individual",
      days: twoDays,
      startingPlaceId: "p017",
      individualBudgetVnd: 1000000,
    });
    expect(session).toEqual({ sessionId, state: "open" });
  });

  it("sends a group start with its group and never a budget", async () => {
    let body: unknown;
    server.use(
      http.post(`${api}/planning-sessions`, async ({ request }) => {
        body = await request.json();
        return HttpResponse.json(planningSession(), { status: 201 });
      }),
    );
    await startPlanningSession(
      client(),
      {
        scope: "group",
        groupId,
        days: twoDays.slice(0, 1),
        startingPlaceId: "p017",
      },
      "en",
    );
    expect(body).toEqual({
      scope: "group",
      groupId,
      days: twoDays.slice(0, 1),
      startingPlaceId: "p017",
    });
    expect(body).not.toHaveProperty("individualBudgetVnd");
  });

  it.each(["vi", "en"] as const)(
    "sends Accept-Language %s with a start",
    async (locale) => {
      let language: string | null = null;
      let authorization: string | null = null;
      server.use(
        http.post(`${api}/planning-sessions`, ({ request }) => {
          language = request.headers.get("Accept-Language");
          authorization = request.headers.get("Authorization");
          return HttpResponse.json(planningSession(), { status: 201 });
        }),
      );
      await startPlanningSession(
        client(),
        {
          scope: "individual",
          days: twoDays,
          startingPlaceId: "p017",
          individualBudgetVnd: 1000000,
        },
        locale,
      );
      expect(language).toBe(locale);
      expect(authorization).toBe("Bearer member-token");
    },
  );

  it("lists open sessions with the limit and the cursor unchanged", async () => {
    const urls: URL[] = [];
    server.use(
      http.get(`${api}/planning-sessions`, ({ request }) => {
        urls.push(new URL(request.url));
        return HttpResponse.json({
          items: [
            {
              sessionId,
              mode: "manual",
              scope: "group",
              group: { groupId, name: "Saigon Weekend" },
              startDate: "2026-12-12",
              endDate: "2026-12-13",
              updatedAt: "2026-12-07T03:00:00Z",
            },
          ],
          nextCursor: null,
        });
      }),
    );
    const signal = new AbortController().signal;
    const first = await listPlanningSessions(client(), signal);
    await listPlanningSessions(client(), signal, "eyJzIjoiMjAyNi0xMi0wNyJ9");
    expect(urls[0]?.searchParams.get("limit")).toBe("50");
    expect(urls[0]?.searchParams.has("cursor")).toBe(false);
    expect(urls[1]?.searchParams.get("cursor")).toBe(
      "eyJzIjoiMjAyNi0xMi0wNyJ9",
    );
    expect(first.items[0]).toMatchObject({
      sessionId,
      scope: "group",
      group: { name: "Saigon Weekend" },
    });
    expect(first.nextCursor).toBeNull();
  });

  it("posts a cancellation to the session's cancellation path", async () => {
    let path = "";
    server.use(
      http.post(`${api}/planning-sessions/:id/cancellation`, ({ request }) => {
        path = new URL(request.url).pathname;
        return HttpResponse.json(
          planningSession({ state: "cancelled", evaluationStatus: "closed" }),
        );
      }),
    );
    const result = await cancelPlanningSession(client(), sessionId);
    expect(path).toBe(`/planning-sessions/${sessionId}/cancellation`);
    expect(result).toEqual({ sessionId, state: "cancelled" });
  });

  it("reads every page of groups and each group's budget, ignoring the members", async () => {
    const second = "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57";
    const cursors: (string | null)[] = [];
    server.use(
      http.get(`${api}/groups`, ({ request }) => {
        const cursor = new URL(request.url).searchParams.get("cursor");
        cursors.push(cursor);
        return HttpResponse.json(
          cursor === null
            ? {
                items: [
                  {
                    groupId,
                    name: "Saigon Weekend",
                    isOrganizer: true,
                    memberCount: 3,
                  },
                ],
                nextCursor: "next",
              }
            : {
                items: [
                  {
                    groupId: second,
                    name: "Chưa có ngân sách",
                    isOrganizer: false,
                    memberCount: 2,
                  },
                ],
                nextCursor: null,
              },
        );
      }),
      http.get(`${api}/groups/:id`, ({ params }) =>
        HttpResponse.json({
          groupId: params.id,
          name: params.id === groupId ? "Saigon Weekend" : "Chưa có ngân sách",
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
            groupBudgetVnd: params.id === groupId ? 3000000 : null,
            myCapVnd: null,
            effectiveCapVnd: null,
          },
        }),
      ),
    );
    const groups = await listMyGroupsWithBudgets(
      client(),
      new AbortController().signal,
    );
    expect(cursors).toEqual([null, "next"]);
    expect(groups).toEqual([
      {
        groupId,
        name: "Saigon Weekend",
        budget: { kind: "set", vnd: 3000000 },
      },
      { groupId: second, name: "Chưa có ngân sách", budget: { kind: "none" } },
    ]);
  });

  it("keeps a group whose details cannot be read, without a budget hint", async () => {
    server.use(
      http.get(`${api}/groups`, () =>
        HttpResponse.json({
          items: [
            {
              groupId,
              name: "Saigon Weekend",
              isOrganizer: true,
              memberCount: 3,
            },
          ],
          nextCursor: null,
        }),
      ),
      http.get(`${api}/groups/:id`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:internal-error",
            title: "Error",
            status: 500,
            detail: "Error",
          },
          { status: 500 },
        ),
      ),
    );
    const groups = await listMyGroupsWithBudgets(
      client(),
      new AbortController().signal,
    );
    expect(groups).toEqual([
      { groupId, name: "Saigon Weekend", budget: { kind: "unknown" } },
    ]);
  });

  it("searches starting places by keyword and language without credentials", async () => {
    let url: URL | undefined;
    let authorization: string | null = "unset";
    server.use(
      http.get(`${api}/places`, ({ request }) => {
        url = new URL(request.url);
        authorization = request.headers.get("Authorization");
        return HttpResponse.json({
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
        });
      }),
    );
    const places = await searchStartingPlaces(
      client(),
      " ben ",
      "en",
      new AbortController().signal,
    );
    expect(url?.searchParams.get("q")).toBe("ben");
    expect(url?.searchParams.get("lang")).toBe("en");
    expect(url?.searchParams.get("limit")).toBe("10");
    expect(authorization).toBeNull();
    expect(places).toEqual([
      { id: "p017", nameVi: "Chợ Bến Thành", nameEn: "Ben Thanh Market" },
    ]);
  });
});
