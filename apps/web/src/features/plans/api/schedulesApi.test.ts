import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import { describePlanningProblem } from "../model/planningProblem";
import {
  evaluationBody,
  personEstimate,
  violationBody,
} from "../../../../tests/support/plans";
import {
  evaluateSharedScheduleEdit,
  getSchedule,
  listMyGroupNames,
  listMySchedules,
  saveSchedule,
  updateSharedSchedule,
} from "./schedulesApi";

const api = "http://127.0.0.1:8080";
const scheduleId = "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e";
const groupId = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
const stopId = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
const linhId = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";
const minhId = "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13";
const signal = () => new AbortController().signal;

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

// The list examples of the contract: an individual summary without a budget
// status and a group summary that is over budget.
const individualSummary = {
  scheduleId,
  mode: "manual",
  scope: "individual",
  group: null,
  startDate: "2026-12-12",
  endDate: "2026-12-12",
  creatorDisplayName: "Linh",
  savedAt: "2026-12-07T03:10:00Z",
  budgetStatus: null,
};
const groupSummary = {
  scheduleId: "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57",
  mode: "manual",
  scope: "group",
  group: { groupId, name: "Saigon Weekend" },
  startDate: "2026-12-12",
  endDate: "2026-12-13",
  creatorDisplayName: "Minh",
  savedAt: "2026-12-07T03:10:00Z",
  budgetStatus: {
    state: "overBudget",
    currentGroupBudgetVnd: 2500000,
    exceededLimits: ["groupBudget"],
    participantsOverCap: [],
  },
};

// The schedule example of the contract.
const place = {
  placeId: "p015",
  nameVi: "Nhà thờ Đức Bà Sài Gòn",
  nameEn: "Saigon Notre-Dame Cathedral Basilica",
  indoorOutdoor: "outdoor",
  available: true,
};
const warning = {
  code: "holidayHoursUnverified",
  message:
    "Holiday opening hours are not verified for this stop. Regular hours were used.",
  date: "2027-01-01",
  civilDate: null,
  stopId,
};
const scheduleBody = {
  scheduleId,
  mode: "manual",
  scope: "group",
  group: { groupId, name: "Saigon Weekend" },
  creatorDisplayName: "Minh",
  savedAt: "2026-12-07T03:10:00Z",
  release: { version: "hcm-r1" },
  days: [{ date: "2027-01-01", opensAtMinute: 480, closesAtMinute: 1260 }],
  startingPlace: {
    placeId: "p017",
    nameVi: "Phố đi bộ Nguyễn Huệ",
    nameEn: "Nguyen Hue Walking Street",
    indoorOutdoor: "outdoor",
    available: true,
  },
  participants: [
    { participantId: linhId, displayName: "Linh", estimateVnd: 0 },
    { participantId: minhId, displayName: "Minh", estimateVnd: 0 },
  ],
  itinerary: [
    {
      date: "2027-01-01",
      stops: [
        { stopId, place, startMinute: 540, endMinute: 600, selections: [] },
      ],
    },
  ],
  totalVnd: 0,
  budgetAtAcceptanceVnd: 3000000,
  warnings: [warning],
  budgetStatus: {
    state: "withinLimits",
    currentGroupBudgetVnd: 3000000,
    exceededLimits: [],
    participantsOverCap: [],
  },
};

function problem(name: string, status: number, extra = {}) {
  return HttpResponse.json(
    {
      type: `urn:tripmind:problem:${name}`,
      title: name,
      status,
      detail: name,
      ...extra,
    },
    { status, headers: { "Content-Type": "application/problem+json" } },
  );
}

describe("saved schedules API", () => {
  describe("listMySchedules", () => {
    it("sends the page size, the group and the cursor unchanged", async () => {
      const urls: URL[] = [];
      server.use(
        http.get(`${api}/schedules`, ({ request }) => {
          urls.push(new URL(request.url));
          return HttpResponse.json({ items: [], nextCursor: null });
        }),
      );
      await listMySchedules(client(), {
        locale: "en",
        signal: signal(),
        groupId: "not-a-uuid",
        cursor: "eyJzIjoiMjAyNi0xMi0wNyJ9",
      });
      await listMySchedules(client(), { locale: "en", signal: signal() });
      expect(urls[0]?.searchParams.get("limit")).toBe("20");
      expect(urls[0]?.searchParams.get("groupId")).toBe("not-a-uuid");
      expect(urls[0]?.searchParams.get("cursor")).toBe(
        "eyJzIjoiMjAyNi0xMi0wNyJ9",
      );
      expect([...(urls[1]?.searchParams.keys() ?? [])]).toEqual(["limit"]);
    });

    it("reads the contract's list examples with their budget statuses", async () => {
      server.use(
        http.get(`${api}/schedules`, () =>
          HttpResponse.json({
            items: [individualSummary, groupSummary],
            nextCursor: "eyJzIjoiMjAyNi0xMi0wNiJ9",
          }),
        ),
      );
      const page = await listMySchedules(client(), {
        locale: "vi",
        signal: signal(),
      });
      expect(page.nextCursor).toBe("eyJzIjoiMjAyNi0xMi0wNiJ9");
      expect(page.items).toHaveLength(2);
      expect(page.items[0]).toMatchObject({
        scheduleId,
        scope: "individual",
        group: null,
        creatorDisplayName: "Linh",
        budgetStatus: null,
      });
      expect(page.items[1]).toMatchObject({
        scope: "group",
        group: { groupId, name: "Saigon Weekend" },
        startDate: "2026-12-12",
        endDate: "2026-12-13",
        budgetStatus: {
          state: "overBudget",
          currentGroupBudgetVnd: 2500000,
          exceededLimits: ["groupBudget"],
          participantsOverCap: [],
        },
      });
    });

    it("accepts a last page with no schedules and extra fields on a summary", async () => {
      server.use(
        http.get(`${api}/schedules`, () =>
          HttpResponse.json({
            items: [{ ...individualSummary, futureField: { a: 1 } }],
            nextCursor: null,
            total: 1,
          }),
        ),
      );
      const page = await listMySchedules(client(), {
        locale: "vi",
        signal: signal(),
      });
      expect(page.items[0]?.scheduleId).toBe(scheduleId);
      expect(page.nextCursor).toBeNull();
    });
  });

  describe("getSchedule", () => {
    it("reads the contract's schedule example in full", async () => {
      server.use(
        http.get(`${api}/schedules/:id`, () => HttpResponse.json(scheduleBody)),
      );
      const result = await getSchedule(client(), scheduleId, {
        locale: "en",
        signal: signal(),
      });
      expect(result).toMatchObject({
        scheduleId,
        scope: "group",
        group: { name: "Saigon Weekend" },
        creatorDisplayName: "Minh",
        days: [
          { date: "2027-01-01", opensAtMinute: 480, closesAtMinute: 1260 },
        ],
        startingPlace: { placeId: "p017", nameEn: "Nguyen Hue Walking Street" },
        participants: [
          { participantId: linhId, displayName: "Linh", estimateVnd: 0 },
          { participantId: minhId, displayName: "Minh", estimateVnd: 0 },
        ],
        release: { version: "hcm-r1" },
        totalVnd: 0,
        budgetAtAcceptanceVnd: 3000000,
        budgetStatus: { state: "withinLimits", exceededLimits: [] },
      });
      expect(result.itinerary[0]?.stops[0]).toMatchObject({
        stopId,
        place: {
          nameVi: "Nhà thờ Đức Bà Sài Gòn",
          indoorOutdoor: "outdoor",
        },
        startMinute: 540,
        endMinute: 600,
      });
      expect(result.warnings).toEqual([warning]);
    });

    it("keeps a warning with an unrecognized code and its message", async () => {
      const unknown = {
        ...warning,
        code: "somethingNew",
        message: "Một điều kiện mới.",
        civilDate: "2027-01-02",
        stopId: null,
      };
      server.use(
        http.get(`${api}/schedules/:id`, () =>
          HttpResponse.json({ ...scheduleBody, warnings: [unknown] }),
        ),
      );
      const result = await getSchedule(client(), scheduleId, {
        locale: "vi",
        signal: signal(),
      });
      expect(result.warnings).toEqual([unknown]);
    });

    it("keeps a selected option that is no longer available with null price fields", async () => {
      const option = {
        optionId: "p015-m2",
        name: "Gửi xe máy",
        priceVnd: null,
        visitChargeRelation: null,
        available: false,
      };
      server.use(
        http.get(`${api}/schedules/:id`, () =>
          HttpResponse.json({
            ...scheduleBody,
            itinerary: [
              {
                date: "2027-01-01",
                stops: [
                  {
                    stopId,
                    place,
                    startMinute: 540,
                    endMinute: 600,
                    selections: [{ participantId: linhId, options: [option] }],
                  },
                ],
              },
            ],
          }),
        ),
      );
      const result = await getSchedule(client(), scheduleId, {
        locale: "vi",
        signal: signal(),
      });
      const selected = result.itinerary[0]?.stops[0]?.selections[0]?.options[0];
      expect(selected).toEqual(option);
    });

    it("accepts extra fields at every level and an individual schedule", async () => {
      server.use(
        http.get(`${api}/schedules/:id`, () =>
          HttpResponse.json({
            ...scheduleBody,
            scope: "individual",
            group: null,
            budgetStatus: null,
            futureField: true,
            participants: [
              {
                participantId: linhId,
                displayName: "Linh",
                estimateVnd: 0,
                future: 1,
              },
            ],
          }),
        ),
      );
      const result = await getSchedule(client(), scheduleId, {
        locale: "vi",
        signal: signal(),
      });
      expect(result).toMatchObject({
        scope: "individual",
        group: null,
        budgetStatus: null,
      });
      expect(result.participants).toHaveLength(1);
    });

    it("encodes the schedule identifier in the path", async () => {
      let pathname = "";
      server.use(
        http.get(`${api}/schedules/:id`, ({ request }) => {
          pathname = new URL(request.url).pathname;
          return HttpResponse.json(scheduleBody);
        }),
      );
      await getSchedule(client(), "a/b c", { locale: "en", signal: signal() });
      expect(pathname).toBe("/schedules/a%2Fb%20c");
    });
  });

  describe("language and credentials", () => {
    it.each(["vi", "en"] as const)(
      "sends Accept-Language %s with both reads",
      async (locale) => {
        const seen: (string | null)[] = [];
        const auth: (string | null)[] = [];
        const record = (request: Request) => {
          seen.push(request.headers.get("Accept-Language"));
          auth.push(request.headers.get("Authorization"));
        };
        server.use(
          http.get(`${api}/schedules`, ({ request }) => {
            record(request);
            return HttpResponse.json({ items: [], nextCursor: null });
          }),
          http.get(`${api}/schedules/:id`, ({ request }) => {
            record(request);
            return HttpResponse.json(scheduleBody);
          }),
        );
        await listMySchedules(client(), { locale, signal: signal() });
        await getSchedule(client(), scheduleId, { locale, signal: signal() });
        expect(seen).toEqual([locale, locale]);
        expect(auth).toEqual(["Bearer member-token", "Bearer member-token"]);
      },
    );
  });

  describe("listMyGroupNames", () => {
    it("follows every page and reads no group's details", async () => {
      const second = "c7e9a1b3-5d7f-4a2c-9e4b-6f8a0c2e4d57";
      const cursors: (string | null)[] = [];
      const detailRequests: string[] = [];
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
                      name: "Đà Lạt",
                      isOrganizer: false,
                      memberCount: 2,
                    },
                  ],
                  nextCursor: null,
                },
          );
        }),
        http.get(`${api}/groups/:id`, ({ request }) => {
          detailRequests.push(new URL(request.url).pathname);
          return HttpResponse.json({});
        }),
      );
      const groups = await listMyGroupNames(client(), signal());
      expect(cursors).toEqual([null, "next"]);
      expect(groups).toEqual([
        { groupId, name: "Saigon Weekend" },
        { groupId: second, name: "Đà Lạt" },
      ]);
      expect(detailRequests).toEqual([]);
    });
  });

  describe("problems", () => {
    const readList = () =>
      listMySchedules(client(), { locale: "en", signal: signal() });
    const readOne = () =>
      getSchedule(client(), scheduleId, { locale: "en", signal: signal() });

    // A read that succeeds fails the test: only a rejection has an outcome.
    async function outcome(read: () => Promise<unknown>) {
      const failure = await read().then(
        () => {
          throw new Error("expected the read to be rejected");
        },
        (error: unknown) => error,
      );
      return describePlanningProblem(failure);
    }

    it("names the rejected parameters of a 400 invalid-planning-query", async () => {
      server.use(
        http.get(`${api}/schedules`, () =>
          problem("invalid-planning-query", 400, {
            invalidParameters: [
              {
                name: "groupId",
                code: "invalidFormat",
                message: "Use a group identifier from your group list.",
              },
              {
                name: "limit",
                code: "outOfRange",
                message: "Choose a page size from 1 to 50.",
              },
            ],
          }),
        ),
      );
      expect(await outcome(readList)).toEqual({
        kind: "invalidQuery",
        parameters: ["groupId", "limit"],
      });
    });

    it("treats a 400 without parameter names as a service error", async () => {
      server.use(
        http.get(`${api}/schedules`, () =>
          problem("invalid-planning-query", 400),
        ),
      );
      expect(await outcome(readList)).toEqual({ kind: "error" });
    });

    it("maps 404 schedule-not-found", async () => {
      server.use(
        http.get(`${api}/schedules/:id`, () =>
          problem("schedule-not-found", 404),
        ),
      );
      expect(await outcome(readOne)).toEqual({ kind: "scheduleNotFound" });
    });

    it("maps 403 access-denied on both reads", async () => {
      server.use(
        http.get(`${api}/schedules`, () => problem("access-denied", 403)),
        http.get(`${api}/schedules/:id`, () => problem("access-denied", 403)),
      );
      expect(await outcome(readList)).toEqual({ kind: "accessDenied" });
      expect(await outcome(readOne)).toEqual({ kind: "accessDenied" });
    });

    it("maps 401 once renewal fails", async () => {
      server.use(
        http.get(`${api}/schedules/:id`, () =>
          problem("invalid-access-token", 401),
        ),
        http.post(`${api}/accounts/session/renewal`, () =>
          problem("renewal-rejected", 401),
        ),
      );
      expect(await outcome(readOne)).toEqual({ kind: "unauthenticated" });
    });

    it("maps 500 and an undocumented body to a service error", async () => {
      server.use(
        http.get(`${api}/schedules`, () => problem("internal-error", 500)),
        http.get(`${api}/schedules/:id`, () =>
          HttpResponse.json({ oops: true }, { status: 404 }),
        ),
      );
      expect(await outcome(readList)).toEqual({ kind: "error" });
      expect(await outcome(readOne)).toEqual({ kind: "error" });
    });

    it("parses sharedEdit, revision, mode and option quantity when present", async () => {
      const withSharedEdit = {
        ...scheduleBody,
        revision: 4,
        mode: "agent",
        sharedEdit: { revision: 4, state: "editable" },
        itinerary: [
          {
            ...scheduleBody.itinerary[0],
            stops: [
              {
                ...scheduleBody.itinerary[0].stops[0],
                selections: [
                  {
                    participantId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
                    options: [
                      {
                        optionId: "p015-m2",
                        name: "Vé vào cổng",
                        priceVnd: 40000,
                        visitChargeRelation: "coversVisit",
                        available: true,
                        quantity: 3,
                      },
                    ],
                  },
                ],
              },
            ],
          },
        ],
      };
      server.use(
        http.get(`${api}/schedules/:id`, () =>
          HttpResponse.json(withSharedEdit),
        ),
      );
      const parsed = await readOne();
      expect(parsed.sharedEdit).toEqual({ revision: 4, state: "editable" });
      expect(parsed.revision).toBe(4);
      expect(parsed.mode).toBe("agent");
      expect(
        parsed.itinerary[0].stops[0].selections[0].options[0].quantity,
      ).toBe(3);
    });
  });

  describe("saveSchedule", () => {
    const sessionId = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
    const idempotencyKey = "7f3c9a2e-5b1d-4e8f-a6c4-2d9b0e7f1a35";
    const reviewed = {
      sessionId,
      inputRevision: 2,
      draftRevision: 5,
      estimateDigest: "e1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e",
    };
    const save = () =>
      saveSchedule(client(), reviewed, { idempotencyKey, locale: "en" });

    it("sends one POST with the four reviewed fields, the key and the language", async () => {
      const seen: {
        body: unknown;
        key: string | null;
        language: string | null;
        auth: string | null;
      }[] = [];
      server.use(
        http.post(`${api}/schedules`, async ({ request }) => {
          seen.push({
            body: await request.json(),
            key: request.headers.get("Idempotency-Key"),
            language: request.headers.get("Accept-Language"),
            auth: request.headers.get("Authorization"),
          });
          return HttpResponse.json(scheduleBody, { status: 201 });
        }),
      );
      await saveSchedule(client(), reviewed, { idempotencyKey, locale: "vi" });
      await saveSchedule(client(), reviewed, { idempotencyKey, locale: "en" });
      expect(seen).toHaveLength(2);
      expect(seen[0]).toEqual({
        body: reviewed,
        key: idempotencyKey,
        language: "vi",
        auth: "Bearer member-token",
      });
      expect(seen[1]?.language).toBe("en");
    });

    it.each([201, 200])(
      "yields the saved schedule with its id for a %i response",
      async (status) => {
        server.use(
          http.post(`${api}/schedules`, () =>
            HttpResponse.json(scheduleBody, { status }),
          ),
        );
        const saved = await save();
        expect(saved.scheduleId).toBe(scheduleId);
        expect(saved.group?.name).toBe("Saigon Weekend");
        expect(saved.warnings).toHaveLength(1);
      },
    );

    const failure = async () => {
      try {
        await save();
        return null;
      } catch (error) {
        return describePlanningProblem(error);
      }
    };

    it("yields the revised evaluation of a changed estimate", async () => {
      const evaluation = evaluationBody({
        participants: [personEstimate({ id: linhId, estimateVnd: 95000 })],
        totalVnd: 95000,
        estimateDigest: "e1.7c1e3a5b9d0f2a4c6e8b0d2f4a6c8e0b",
      });
      server.use(
        http.post(`${api}/schedules`, () =>
          problem("estimate-changed", 409, { evaluation }),
        ),
      );
      expect(await failure()).toEqual({ kind: "estimateChanged", evaluation });
    });

    it("yields the violations and evaluation of an invalid schedule", async () => {
      const violations = [
        violationBody("travelGap", "Leave at least 8 minutes to ride.", {
          stopId,
        }),
        violationBody("visitChargeUnresolved", "The charge is unknown.", {
          stopId,
        }),
      ];
      const evaluation = evaluationBody({ violations, saveable: false });
      server.use(
        http.post(`${api}/schedules`, () =>
          problem("schedule-invalid", 422, { violations, evaluation }),
        ),
      );
      const outcome = await failure();
      expect(outcome).toEqual({
        kind: "scheduleInvalid",
        violations,
        evaluation,
      });
    });

    it.each([
      [
        "a reused key",
        () => problem("idempotency-key-reused", 409),
        "idempotencyKeyReused",
      ],
      [
        "a closed session",
        () =>
          problem("planning-session-closed", 409, {
            state: "saved",
            scheduleId,
          }),
        "sessionClosed",
      ],
      [
        "a stale revision",
        () =>
          problem("planning-revision-stale", 409, {
            currentInputRevision: 3,
            currentDraft: { draftRevision: 6, itinerary: [] },
          }),
        "revisionStale",
      ],
      [
        "a missing session",
        () => problem("planning-session-not-found", 404),
        "sessionNotFound",
      ],
      [
        "a forbidden account",
        () => problem("access-denied", 403),
        "accessDenied",
      ],
      [
        "no active release",
        () => problem("places-unavailable", 503),
        "unavailable",
      ],
      ["a service failure", () => problem("internal-error", 500), "error"],
      [
        "a malformed key",
        () => problem("invalid-idempotency-key", 400),
        "error",
      ],
      [
        "a changed estimate without its evaluation",
        () => problem("estimate-changed", 409),
        "error",
      ],
    ])("maps %s", async (_name, respond, kind) => {
      server.use(http.post(`${api}/schedules`, respond));
      expect((await failure())?.kind).toBe(kind);
    });

    it("maps 401 once renewal fails", async () => {
      server.use(
        http.post(`${api}/schedules`, () =>
          problem("invalid-access-token", 401),
        ),
        http.post(`${api}/accounts/session/renewal`, () =>
          problem("renewal-rejected", 401),
        ),
      );
      expect(await failure()).toEqual({ kind: "unauthenticated" });
    });

    it("maps a network failure to a service error", async () => {
      server.use(http.post(`${api}/schedules`, () => HttpResponse.error()));
      expect(await failure()).toEqual({ kind: "error" });
    });

    it("reads a saved body that lacks its required fields as a service error", async () => {
      server.use(
        http.post(`${api}/schedules`, () =>
          HttpResponse.json({ scheduleId }, { status: 201 }),
        ),
      );
      expect(await failure()).toEqual({ kind: "error" });
    });
  });

  describe("evaluateSharedScheduleEdit & updateSharedSchedule", () => {
    const evalBody = {
      revision: 3,
      evaluatedAt: "2026-12-15T03:00:00Z",
      release: { version: "hcm-r1" },
      currentGroupBudgetVnd: 200000,
      participants: [
        {
          participantId: linhId,
          displayName: "Linh",
          estimateVnd: 5000,
          complete: true,
          exceedsApplicableCap: false,
        },
      ],
      stops: [
        {
          stopId,
          costs: [
            {
              participantId: linhId,
              visitChargeVnd: 0,
              addOnsVnd: 5000,
              totalVnd: 5000,
            },
          ],
        },
      ],
      totalVnd: 5000,
      violations: [],
      warnings: [],
      reviewDigest: "r1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e",
    };

    const editPayload = {
      revision: 3,
      itinerary: [
        {
          date: "2027-01-01",
          stops: [
            {
              stopId,
              placeId: "p015",
              startMinute: 540,
              endMinute: 600,
              selections: [],
            },
          ],
        },
      ],
    };

    it("parses a valid evaluation response", async () => {
      server.use(
        http.post(`${api}/schedules/:id/evaluation`, () =>
          HttpResponse.json(evalBody),
        ),
      );
      const res = await evaluateSharedScheduleEdit(
        client(),
        scheduleId,
        editPayload,
        { locale: "en", signal: signal() },
      );
      expect(res.reviewDigest).toBe("r1.2b9f0c7d4a6e8b1f3c5d7e9a0b2c4d6e");
      expect(res.totalVnd).toBe(5000);
    });

    it("parses 409 shared-schedule-review-required with evaluation", async () => {
      server.use(
        http.patch(`${api}/schedules/:id`, () =>
          HttpResponse.json(
            {
              type: "urn:tripmind:problem:shared-schedule-review-required",
              title: "Review updated estimate",
              status: 409,
              detail: "Spending changed.",
              evaluation: { ...evalBody, totalVnd: 15000 },
            },
            { status: 409 },
          ),
        ),
      );
      await expect(
        updateSharedSchedule(
          client(),
          scheduleId,
          { ...editPayload, reviewDigest: "r1.old" },
          { locale: "en" },
        ),
      ).rejects.toMatchObject({
        status: 409,
        problem: {
          type: "urn:tripmind:problem:shared-schedule-review-required",
          evaluation: { totalVnd: 15000 },
        },
      });
    });

    it("parses 200 updated schedule response", async () => {
      server.use(
        http.patch(`${api}/schedules/:id`, () =>
          HttpResponse.json({
            ...scheduleBody,
            sharedEdit: { revision: 4, state: "editable" },
          }),
        ),
      );
      const updated = await updateSharedSchedule(
        client(),
        scheduleId,
        { ...editPayload, reviewDigest: "r1.digest" },
        { locale: "en" },
      );
      expect(updated.sharedEdit?.revision).toBe(4);
    });
  });
});
