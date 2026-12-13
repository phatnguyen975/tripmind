import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { ZodError } from "zod";
import { createHttpClient, createSessionManager } from "@/shared/api";
import {
  plannerSession,
  stopUuid,
} from "../../../../tests/support/plannerFixtures";
import {
  adoptedSession,
  agentResult as sharedResult,
  travelers,
} from "../../../../tests/support/proposalFixtures";
import { server } from "../../../../tests/support/server";
import { describePlanningProblem } from "../model/planningProblem";
import { agentResultSchema } from "./agentRunSchemas";
import { planningSessionSchema } from "./planningSchemas";
import {
  adoptAgentRunResult,
  confirmAgentSelection,
  getAgentProposal,
  getAgentRun,
  getAgentRunResult,
  replaceAgentSelection,
  startAgentRun,
} from "./agentRunsApi";

const api = "http://127.0.0.1:8080";
const sessionId = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
const runId = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
const idempotencyKey = "d48af625-951e-457d-afd7-14572d126c3c";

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

/** The contract's queued snapshot. */
function run(overrides: Record<string, unknown> = {}) {
  return {
    runId,
    inputRevision: 1,
    progressRevision: 1,
    state: "queued",
    phase: "proposal",
    milestone: "queued",
    proposalAvailable: false,
    resultAvailable: false,
    actions: {
      editSelection: false,
      confirmSelection: false,
      adoptResult: false,
    },
    selectionRevision: null,
    outcome: null,
    ...overrides,
  };
}

describe("Agent runs API", () => {
  it.each([
    ["an admission", 202],
    ["a replay", 200],
  ])(
    "starts a run with its revision, language and key on %s",
    async (_name, status) => {
      let sent: unknown;
      server.use(
        http.post(
          `${api}/planning-sessions/${sessionId}/agent-runs`,
          async ({ request }) => {
            sent = {
              body: await request.json(),
              key: request.headers.get("Idempotency-Key"),
              locale: request.headers.get("Accept-Language"),
              authorization: request.headers.get("Authorization"),
            };
            return HttpResponse.json(run(), { status });
          },
        ),
      );

      const snapshot = await startAgentRun(
        client(),
        sessionId,
        { inputRevision: 1, language: "vi" },
        { idempotencyKey, locale: "en" },
      );

      expect(sent).toEqual({
        body: { inputRevision: 1, language: "vi" },
        key: idempotencyKey,
        locale: "en",
        authorization: "Bearer member-token",
      });
      expect(snapshot).toEqual(run());
    },
  );

  it("reads a snapshot, keeping milestone and outcome codes it does not know", async () => {
    const limited = run({
      progressRevision: 9,
      state: "limited",
      phase: "repair",
      milestone: "somethingNewer",
      proposalAvailable: true,
      resultAvailable: true,
      actions: {
        editSelection: false,
        confirmSelection: false,
        adoptResult: true,
      },
      selectionRevision: 2,
      outcome: { code: "newLimit", message: "Stopped.", severity: "error" },
    });
    let locale: string | null = null;
    server.use(
      http.get(
        `${api}/planning-sessions/${sessionId}/agent-runs/${runId}`,
        ({ request }) => {
          locale = request.headers.get("Accept-Language");
          return HttpResponse.json(limited);
        },
      ),
    );

    const snapshot = await getAgentRun(client(), sessionId, runId, {
      locale: "vi",
      signal: new AbortController().signal,
    });

    expect(snapshot).toEqual(limited);
    expect(locale).toBe("vi");
  });
});

const runUrl = `${api}/planning-sessions/${sessionId}/agent-runs/${runId}`;
const participantId = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";

const selection = {
  selectionRevision: 1,
  pinnedPlaceIds: ["p017"],
  removedPlaceIds: [],
  confirmed: false,
};

function candidate(placeId = "p017", score = 8) {
  return {
    place: {
      placeId,
      nameVi: "Phố đi bộ Nguyễn Huệ",
      nameEn: "Nguyen Hue Walking Street",
      indoorOutdoor: "outdoor",
      available: true,
    },
    scores: [
      { participantId, score, rationale: "Phù hợp với sở thích đi bộ." },
    ],
  };
}

function proposal(overrides: Record<string, unknown> = {}) {
  return {
    runId,
    inputRevision: 1,
    release: { version: "hcm-r1" },
    language: "vi",
    kind: "complete",
    candidates: [candidate()],
    dayFrame: [{ date: "2026-12-12", period: "morning", placeIds: ["p017"] }],
    selection,
    ...overrides,
  };
}

const read = () =>
  getAgentProposal(client(), sessionId, runId, {
    locale: "en",
    signal: new AbortController().signal,
  });

const replace = () =>
  replaceAgentSelection(
    client(),
    sessionId,
    runId,
    { selectionRevision: 1, pinnedPlaceIds: ["p017"], removedPlaceIds: [] },
    "en",
  );

const confirm = () =>
  confirmAgentSelection(
    client(),
    sessionId,
    runId,
    { selectionRevision: 2 },
    "en",
  );

const serveProposal = (body: Record<string, unknown>) =>
  server.use(http.get(`${runUrl}/proposal`, () => HttpResponse.json(body)));

describe("Agent proposal API", () => {
  it("reads a complete proposal with its scores, day frame and selection", async () => {
    let sent: unknown;
    server.use(
      http.get(`${runUrl}/proposal`, ({ request }) => {
        sent = {
          locale: request.headers.get("Accept-Language"),
          authorization: request.headers.get("Authorization"),
        };
        return HttpResponse.json(proposal());
      }),
    );

    await expect(read()).resolves.toEqual(proposal());
    expect(sent).toEqual({
      locale: "en",
      authorization: "Bearer member-token",
    });
  });

  it("reads a partial proposal with a null selection", async () => {
    const partial = proposal({
      kind: "partial",
      candidates: [{ ...candidate(), scores: [] }],
      dayFrame: [],
      selection: null,
    });
    serveProposal(partial);

    await expect(read()).resolves.toEqual(partial);
  });

  it.each([
    ["a complete proposal without a selection", { selection: null }],
    ["a partial proposal with a selection", { kind: "partial" }],
    ["a score above 10", { candidates: [candidate("p017", 10.5)] }],
    ["a score below 0", { candidates: [candidate("p017", -1)] }],
    [
      "more than twelve candidates",
      {
        candidates: Array.from({ length: 13 }, (_, i) => candidate(`p${i}`)),
      },
    ],
  ])("rejects %s as unreadable", async (_name, overrides) => {
    serveProposal(proposal(overrides));

    await expect(read()).rejects.toBeInstanceOf(ZodError);
  });

  it("accepts twelve candidates and the score bounds", async () => {
    const full = proposal({
      candidates: Array.from({ length: 12 }, (_, i) =>
        candidate(`p${i}`, i % 2 ? 10 : 0),
      ),
    });
    serveProposal(full);

    await expect(read()).resolves.toEqual(full);
  });
});

describe("Agent selection API", () => {
  it("replaces the selection with the complete sets", async () => {
    let sent: unknown;
    const saved = { ...selection, selectionRevision: 2 };
    server.use(
      http.put(`${runUrl}/selection`, async ({ request }) => {
        sent = await request.json();
        return HttpResponse.json(saved);
      }),
    );

    await expect(replace()).resolves.toEqual(saved);
    expect(sent).toEqual({
      selectionRevision: 1,
      pinnedPlaceIds: ["p017"],
      removedPlaceIds: [],
    });
  });

  it.each([
    ["a confirmation", 202],
    ["a replay", 200],
  ])(
    "sends only the revision and returns the run on %s",
    async (_name, status) => {
      let sent: unknown;
      const queued = run({ phase: "generation", selectionRevision: 2 });
      server.use(
        http.post(`${runUrl}/confirmation`, async ({ request }) => {
          sent = await request.json();
          return HttpResponse.json(queued, { status });
        }),
      );

      await expect(confirm()).resolves.toEqual(queued);
      expect(sent).toEqual({ selectionRevision: 2 });
    },
  );
});

const readResult = () =>
  getAgentRunResult(client(), sessionId, runId, {
    locale: "en",
    signal: new AbortController().signal,
  });

const adopt = () =>
  adoptAgentRunResult(
    client(),
    sessionId,
    runId,
    { inputRevision: 1, draftRevision: 4, resultRevision: 7 },
    "en",
  );

function resultDay(date = "2026-12-12") {
  return {
    date,
    stops: [
      {
        stopId: stopUuid(1),
        place: candidate().place,
        startMinute: 540,
        endMinute: 600,
        selections: [
          {
            participantId,
            options: [
              {
                optionId: "p015-m2",
                name: "Gửi xe máy",
                quantity: 2,
                priceVnd: 5000,
                visitChargeRelation: "addOn",
                available: true,
              },
            ],
          },
        ],
      },
    ],
  };
}

const resultDays = (count: number) =>
  Array.from({ length: count }, (_, i) => resultDay(`2026-12-${12 + i}`));

const spending = {
  participants: [
    {
      participantId,
      displayName: "Linh",
      estimateVnd: 10000,
      complete: true,
      exceedsApplicableCap: false,
    },
  ],
  stops: [
    {
      stopId: stopUuid(1),
      costs: [
        {
          participantId,
          visitChargeVnd: 0,
          addOnsVnd: 10000,
          totalVnd: 10000,
        },
      ],
    },
  ],
  totalVnd: 10000,
};

const violation = {
  code: "travelGap",
  message: "Leave at least 8 minutes to ride.",
  date: "2026-12-12",
  civilDate: null,
  stopId: stopUuid(1),
  participantId: null,
  optionId: null,
};

const warning = {
  code: "forecastUnavailable",
  message: "No forecast covers this stop.",
  date: "2026-12-12",
  civilDate: null,
  stopId: stopUuid(1),
};

function validation(overrides: Record<string, unknown> = {}) {
  return {
    state: "valid",
    spending,
    violations: [],
    warnings: [warning],
    ...overrides,
  };
}

const invalid = validation({ state: "invalid", violations: [violation] });
const unchecked = validation({ state: "unchecked", spending: null });

/** A valid result that generation applied to the draft. */
function agentResult(overrides: Record<string, unknown> = {}) {
  return {
    runId,
    resultRevision: 7,
    inputRevision: 1,
    selectionRevision: 2,
    appliedDraftRevision: 4,
    release: { version: "hcm-r1" },
    itinerary: [resultDay()],
    validation: validation(),
    ...overrides,
  };
}

const serveResult = (body: Record<string, unknown>) =>
  server.use(http.get(`${runUrl}/result`, () => HttpResponse.json(body)));

describe("Agent result API", () => {
  it("reads a result with the creator's token and language", async () => {
    let sent: unknown;
    server.use(
      http.get(`${runUrl}/result`, ({ request }) => {
        sent = {
          locale: request.headers.get("Accept-Language"),
          authorization: request.headers.get("Authorization"),
        };
        return HttpResponse.json(agentResult());
      }),
    );

    await expect(readResult()).resolves.toEqual(agentResult());
    expect(sent).toEqual({
      locale: "en",
      authorization: "Bearer member-token",
    });
  });

  it.each([
    [
      "an invalid result that was not applied",
      { appliedDraftRevision: null, validation: invalid },
    ],
    [
      "an unchecked preview without stops",
      { appliedDraftRevision: null, itinerary: [], validation: unchecked },
    ],
    ["seven itinerary days", { itinerary: resultDays(7) }],
  ])("reads %s", async (_name, overrides) => {
    serveResult(agentResult(overrides));

    await expect(readResult()).resolves.toEqual(agentResult(overrides));
  });

  it.each([
    [
      "a valid result with violations",
      { validation: validation({ violations: [violation] }) },
    ],
    [
      "an invalid result without violations",
      { validation: validation({ state: "invalid" }) },
    ],
    [
      "an unchecked result with spending",
      { validation: validation({ state: "unchecked" }) },
    ],
    [
      "a valid result without spending",
      { validation: validation({ spending: null }) },
    ],
    [
      "an invalid result without spending",
      { validation: { ...invalid, spending: null } },
    ],
    ["eight itinerary days", { itinerary: resultDays(8) }],
  ])("rejects %s as unreadable", async (_name, overrides) => {
    serveResult(agentResult(overrides));

    await expect(readResult()).rejects.toBeInstanceOf(ZodError);
  });
});

describe("Agent result adoption API", () => {
  it("sends only the three revisions and returns the updated session", async () => {
    let sent: unknown;
    const session = plannerSession({
      mode: "agent",
      currentRunId: runId,
      draftRevision: 5,
      itinerary: {
        "2026-12-12": [
          {
            stopId: stopUuid(1),
            placeId: "p015",
            startMinute: 540,
            endMinute: 600,
          },
        ],
      },
    });
    server.use(
      http.post(`${runUrl}/result/adoption`, async ({ request }) => {
        sent = {
          body: await request.json(),
          locale: request.headers.get("Accept-Language"),
          authorization: request.headers.get("Authorization"),
        };
        return HttpResponse.json(session);
      }),
    );

    await expect(adopt()).resolves.toEqual(session);
    expect(sent).toEqual({
      body: { inputRevision: 1, draftRevision: 4, resultRevision: 7 },
      locale: "en",
      authorization: "Bearer member-token",
    });
  });

  it("keeps each result and adoption conflict distinct", async () => {
    const currentDraft = {
      draftRevision: 6,
      itinerary: [
        {
          date: "2026-12-12",
          stops: [{ ...resultDay().stops[0], selections: [] }],
        },
      ],
    };
    const outcome = async (
      method: "get" | "post",
      path: string,
      call: () => Promise<unknown>,
      type: string,
      extra: Record<string, unknown> = {},
    ) => {
      server.use(
        http[method](`${runUrl}/${path}`, () =>
          HttpResponse.json(
            {
              type: `urn:tripmind:problem:${type}`,
              title: "Problem",
              status: 409,
              detail: "Problem",
              ...extra,
            },
            { status: 409 },
          ),
        ),
      );
      return describePlanningProblem(
        await call().catch((error: unknown) => error),
      );
    };
    const adoption = (type: string, extra?: Record<string, unknown>) =>
      outcome("post", "result/adoption", adopt, type, extra);

    expect([
      await outcome("get", "result", readResult, "agent-result-unavailable"),
      await adoption("agent-result-stale"),
      await adoption("agent-result-not-editable"),
      await adoption("planning-session-closed", {
        state: "cancelled",
        scheduleId: null,
      }),
      await adoption("planning-revision-stale", {
        currentInputRevision: 2,
        currentDraft,
      }),
    ]).toEqual([
      { kind: "agentResultUnavailable" },
      { kind: "agentResultStale" },
      { kind: "agentResultNotEditable" },
      { kind: "sessionClosed", state: "cancelled", scheduleId: null },
      { kind: "revisionStale", currentInputRevision: 2, currentDraft },
    ]);
  });
});

describe("Agent run plan access handling", () => {
  const calls = [
    ["read", "get", "proposal", read],
    ["replace", "put", "selection", replace],
    ["confirm", "post", "confirmation", confirm],
    ["result", "get", "result", readResult],
    ["adopt", "post", "result/adoption", adopt],
  ] as const;

  it.each(
    calls.flatMap((call) =>
      (
        [
          [401, "invalid-access-token", "unauthenticated"],
          [403, "access-denied", "accessDenied"],
          [404, "planning-session-not-found", "sessionNotFound"],
          [404, "agent-run-not-found", "runNotFound"],
        ] as const
      ).map((outcome) => [...call, ...outcome] as const),
    ),
  )(
    "%s follows plan access handling (%s %s %i %s)",
    async (_name, method, path, call, status, type, kind) => {
      server.use(
        http[method](`${runUrl}/${path}`, () =>
          HttpResponse.json(
            {
              type: `urn:tripmind:problem:${type}`,
              title: "Problem",
              status,
              detail: "Problem",
            },
            { status },
          ),
        ),
        http.post(`${api}/accounts/session/renewal`, () =>
          HttpResponse.json(
            {
              type: "urn:tripmind:problem:renewal-rejected",
              title: "Problem",
              status: 401,
              detail: "Problem",
            },
            { status: 401 },
          ),
        ),
      );

      const failure = await call().catch((error: unknown) => error);

      expect(describePlanningProblem(failure).kind).toBe(kind);
    },
  );
});

describe("shared result fixtures", () => {
  // The route tests serve these; one the client rejects would hide as an
  // unreadable result.
  it.each(["valid", "invalid", "unchecked"] as const)(
    "accepts the %s result",
    (state) => {
      expect(() =>
        agentResultSchema.parse(sharedResult(travelers(2), { state })),
      ).not.toThrow();
    },
  );

  // An unreadable answer to an adoption reads as a lost one, so the fixture
  // itself is checked.
  it("accepts the adopted session", () => {
    expect(() =>
      planningSessionSchema.parse(adoptedSession(travelers(2), 2)),
    ).not.toThrow();
  });
});
