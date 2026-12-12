import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import { getAgentRun, startAgentRun } from "./agentRunsApi";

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
