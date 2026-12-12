import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import {
  linh,
  minh,
  plannerSession,
  plannerSessionId,
} from "../../../../tests/support/plans";
import { describePlanningProblem } from "../model/planningProblem";
import {
  cancelPlanningSession,
  changePlanningInputs,
  getPlannedPlace,
  getPlanningSession,
  listMyGroupsWithBudgets,
  listPlanningSessions,
  plansQueryKeys,
  replacePlanningDraft,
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
  it("keeps the mode of each open session", async () => {
    const summary = {
      sessionId,
      mode: "agent",
      scope: "individual",
      group: null,
      startDate: "2026-12-12",
      endDate: "2026-12-13",
      updatedAt: "2026-12-07T03:00:00Z",
    };
    const items = [summary, { ...summary, mode: "manual" }];
    server.use(
      http.get(`${api}/planning-sessions`, () =>
        HttpResponse.json({ items, nextCursor: null }),
      ),
    );
    const page = await listPlanningSessions(
      client(),
      new AbortController().signal,
    );
    expect(page.items).toEqual(items);
  });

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

// The contract's own session example, read with no evaluation while no
// checked release is active.
const contractSession = {
  sessionId: "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13",
  mode: "manual",
  state: "open",
  scheduleId: null,
  createdAt: "2026-12-07T02:55:00Z",
  updatedAt: "2026-12-07T02:55:00Z",
  inputRevision: 1,
  inputs: {
    scope: "individual",
    group: null,
    days: [{ date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 }],
    startingPlace: {
      placeId: "p017",
      nameVi: "Phố đi bộ Nguyễn Huệ",
      nameEn: "Nguyen Hue Walking Street",
      indoorOutdoor: "outdoor",
      available: true,
    },
    individualBudgetVnd: 1000000,
    participants: [
      {
        participantId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
        displayName: "Linh",
        isCreator: true,
      },
    ],
  },
  participantChoices: null,
  draft: { draftRevision: 1, itinerary: [] },
  evaluationStatus: "unavailable",
  evaluation: null,
};

// The contract's place details example.
const contractPlace = {
  release: { version: "hcm-r1" },
  id: "p900",
  nameVi: "Bảo tàng Mỹ thuật Mẫu",
  nameEn: "Sample Fine Arts Museum",
  type: { code: "museum", labelVi: "Bảo tàng" },
  district: "Quận 1",
  address: "1 Đường Mẫu, phường Bến Thành, Quận 1, TP.HCM",
  description: "Bảo tàng mỹ thuật mẫu dùng cho ví dụ hợp đồng.",
  location: { latitude: 10.77, longitude: 106.7, precision: "poi" },
  weeklyHours: { mon: [{ opens: "08:00", closes: "17:00" }] },
  openingHoursNote: null,
  listedVisitPriceVnd: 60000,
  priceLevel: 2,
  images: [],
  pricedOptions: [
    {
      id: "m901",
      name: "Vé tham quan người lớn",
      kind: "ticket",
      priceVnd: 60000,
      visitChargeRelation: "coversVisit",
    },
    {
      id: "m903",
      name: "Phí chụp ảnh chuyên nghiệp",
      kind: "service",
      priceVnd: 100000,
      visitChargeRelation: "unresolved",
    },
  ],
  sources: [],
  checkedOn: "2026-11-24",
};

const s1 = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";

describe("planner API", () => {
  it("reads a session in the selected language and accepts the contract example", async () => {
    let language: string | null = null;
    let authorization: string | null = null;
    server.use(
      http.get(`${api}/planning-sessions/:id`, ({ request }) => {
        language = request.headers.get("Accept-Language");
        authorization = request.headers.get("Authorization");
        return HttpResponse.json(contractSession);
      }),
    );
    const session = await getPlanningSession(
      client(),
      plannerSessionId,
      "en",
      new AbortController().signal,
    );
    expect(language).toBe("en");
    expect(authorization).toBe("Bearer member-token");
    expect(session.evaluationStatus).toBe("unavailable");
    expect(session.inputs.startingPlace.nameEn).toBe(
      "Nguyen Hue Walking Street",
    );
  });

  it("reads a group session whose evaluation has violation codes it does not know", async () => {
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        HttpResponse.json(
          plannerSession({
            scope: "group",
            itinerary: {
              "2026-12-13": [
                {
                  stopId: s1,
                  placeId: "p002",
                  startMinute: 540,
                  endMinute: 630,
                  selections: { [minh]: ["p002-m2"] },
                },
              ],
            },
            days: [
              { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
            ],
            violations: [
              {
                code: "outsideTripDates",
                message: "This stop is on a date no longer in the trip.",
                stopId: s1,
              },
              { code: "somethingNew", message: "A rule added later." },
            ],
          }),
        ),
      ),
    );
    const session = await getPlanningSession(
      client(),
      plannerSessionId,
      "vi",
      new AbortController().signal,
    );
    expect(session.evaluation?.violations.map((item) => item.code)).toEqual([
      "outsideTripDates",
      "somethingNew",
    ]);
    expect(session.draft.itinerary[0].stops[0].selections).toEqual([
      expect.objectContaining({ participantId: minh }),
    ]);
    expect(session.participantChoices?.eligibleMembers).toHaveLength(3);
  });

  it("reads the contract's evaluation example with costs, a violation and a warning", async () => {
    const stopA = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
    const stopB = "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46";
    const base = plannerSession({
      itinerary: {
        "2026-12-12": [
          { stopId: stopA, placeId: "p001", startMinute: 540, endMinute: 630 },
          { stopId: stopB, placeId: "p015", startMinute: 660, endMinute: 690 },
        ],
      },
    });
    const evaluation = {
      evaluatedAt: "2026-12-07T03:00:00Z",
      release: { version: "hcm-r1" },
      inputRevision: 2,
      draftRevision: 5,
      budget: { kind: "individual", amountVnd: 1000000 },
      participants: [
        {
          participantId: linh,
          displayName: "Linh",
          estimateVnd: 90000,
          complete: true,
          exceedsApplicableCap: false,
        },
      ],
      stops: [
        {
          stopId: stopA,
          costs: [
            {
              participantId: linh,
              visitChargeVnd: 60000,
              addOnsVnd: 25000,
              totalVnd: 85000,
            },
          ],
        },
        {
          stopId: stopB,
          costs: [
            {
              participantId: linh,
              visitChargeVnd: 0,
              addOnsVnd: 5000,
              totalVnd: 5000,
            },
          ],
        },
      ],
      totalVnd: 90000,
      violations: [
        {
          code: "travelGap",
          message:
            "Leave at least 8 minutes to ride from War Remnants Museum to Museum of Vietnamese History.",
          date: "2026-12-12",
          civilDate: null,
          stopId: stopA,
          participantId: null,
          optionId: null,
        },
        // Only `code` and `message` are required.
        { code: "scheduleEmpty", message: "Add at least one stop." },
      ],
      warnings: [
        {
          code: "holidayHoursUnverified",
          message:
            "Holiday opening hours are not verified for this stop. Regular hours were used.",
          date: "2027-01-01",
          civilDate: null,
          stopId: stopA,
        },
      ],
      saveable: false,
      estimateDigest: "e1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e",
    };
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        HttpResponse.json({ ...base, evaluation }),
      ),
    );
    const session = await getPlanningSession(
      client(),
      plannerSessionId,
      "en",
      new AbortController().signal,
    );
    expect(session.evaluation?.stops[1].costs[0].visitChargeVnd).toBe(0);
    expect(session.evaluation?.warnings[0].date).toBe("2027-01-01");
    expect(session.evaluation?.violations[0].stopId).toBe(stopA);
  });

  it("changes only the given inputs with the input revision", async () => {
    let body: unknown;
    let language: string | null = null;
    server.use(
      http.patch(
        `${api}/planning-sessions/:id`,
        async ({ request, params }) => {
          expect(params.id).toBe(plannerSessionId);
          language = request.headers.get("Accept-Language");
          body = await request.json();
          return HttpResponse.json(
            plannerSession({
              scope: "group",
              inputRevision: 3,
              participants: [linh],
            }),
          );
        },
      ),
    );
    const session = await changePlanningInputs(
      client(),
      plannerSessionId,
      { inputRevision: 2, participantIds: [linh] },
      "vi",
    );
    expect(body).toEqual({ inputRevision: 2, participantIds: [linh] });
    expect(language).toBe("vi");
    expect(session.inputRevision).toBe(3);
  });

  it("stores the whole draft with its revision", async () => {
    let body: unknown;
    let language: string | null = null;
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
        language = request.headers.get("Accept-Language");
        body = await request.json();
        return HttpResponse.json(plannerSession({ draftRevision: 5 }));
      }),
    );
    const request = {
      draftRevision: 4,
      itinerary: [
        {
          date: "2026-12-12",
          stops: [
            {
              placeId: "p001",
              startMinute: 540,
              endMinute: 630,
              selections: [],
            },
          ],
        },
      ],
    };
    const session = await replacePlanningDraft(
      client(),
      plannerSessionId,
      request,
      "en",
    );
    expect(body).toEqual(request);
    expect(language).toBe("en");
    expect(session.draft.draftRevision).toBe(5);
  });

  it("yields the current revisions and draft when a stored draft is stale", async () => {
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:planning-revision-stale",
            title: "This plan changed elsewhere",
            status: 409,
            detail: "Your plan was changed in another tab.",
            currentInputRevision: 2,
            currentDraft: { draftRevision: 5, itinerary: [] },
          },
          { status: 409 },
        ),
      ),
    );
    const failure = await replacePlanningDraft(
      client(),
      plannerSessionId,
      { draftRevision: 4, itinerary: [] },
      "vi",
    ).catch((error: unknown) => error);
    expect(describePlanningProblem(failure)).toEqual({
      kind: "revisionStale",
      currentInputRevision: 2,
      currentDraft: { draftRevision: 5, itinerary: [] },
    });
  });

  it("reads a place's options and typical duration without credentials", async () => {
    let authorization: string | null = "unset";
    server.use(
      http.get(`${api}/places/:id`, ({ request }) => {
        authorization = request.headers.get("Authorization");
        return HttpResponse.json({ ...contractPlace, typicalDurationMin: 90 });
      }),
    );
    const place = await getPlannedPlace(
      client(),
      "p900",
      new AbortController().signal,
    );
    expect(authorization).toBeNull();
    expect(place).toEqual({
      id: "p900",
      nameVi: "Bảo tàng Mỹ thuật Mẫu",
      nameEn: "Sample Fine Arts Museum",
      typicalDurationMin: 90,
      pricedOptions: [
        {
          id: "m901",
          name: "Vé tham quan người lớn",
          priceVnd: 60000,
          visitChargeRelation: "coversVisit",
        },
        {
          id: "m903",
          name: "Phí chụp ảnh chuyên nghiệp",
          priceVnd: 100000,
          visitChargeRelation: "unresolved",
        },
      ],
    });
  });

  it("gives a new stop 60 minutes when an older server omits the typical duration", async () => {
    server.use(
      http.get(`${api}/places/:id`, () => HttpResponse.json(contractPlace)),
    );
    const place = await getPlannedPlace(
      client(),
      "p900",
      new AbortController().signal,
    );
    expect(place.typicalDurationMin).toBe(60);
  });

  it("reports a place that left the active release", async () => {
    server.use(
      http.get(`${api}/places/:id`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:place-not-found",
            title: "Place not found",
            status: 404,
            detail: "This place is not in the current checked places.",
          },
          { status: 404 },
        ),
      ),
    );
    const failure = await getPlannedPlace(
      client(),
      "p900",
      new AbortController().signal,
    ).catch((error: unknown) => error);
    expect(describePlanningProblem(failure)).toEqual({ kind: "placeNotFound" });
  });

  it("keys a session read by account, session and language", () => {
    expect(plansQueryKeys.session("member-1", plannerSessionId, "vi")).toEqual([
      "plans",
      "member-1",
      "session",
      plannerSessionId,
      "vi",
    ]);
  });
});
