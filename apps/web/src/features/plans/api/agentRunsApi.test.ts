import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { ZodError } from "zod";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import { describePlanningProblem } from "../model/planningProblem";
import {
  confirmAgentSelection,
  getAgentProposal,
  getAgentRun,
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

  const calls = [
    ["read", "get", "proposal", read],
    ["replace", "put", "selection", replace],
    ["confirm", "post", "confirmation", confirm],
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
