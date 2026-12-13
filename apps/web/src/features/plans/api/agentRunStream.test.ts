import { http, HttpResponse } from "msw";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import { describePlanningProblem } from "../model/planningProblem";
import type { AgentRun } from "./agentRunSchemas";
import { streamAgentRunProgress } from "./agentRunStream";

const api = "http://127.0.0.1:8080";
const sessionId = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
const runId = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
const eventsUrl = `${api}/planning-sessions/${sessionId}/agent-runs/${runId}/events`;

function signedInClient(fetchImpl?: typeof fetch) {
  const sessionManager = createSessionManager({ baseUrl: api });
  sessionManager.setSession(session("member-token"));
  return {
    sessionManager,
    client: createHttpClient({ baseUrl: api, sessionManager, fetchImpl }),
  };
}

function session(accessToken: string, accountId = "member-1") {
  return {
    outcome: "signedIn" as const,
    accessToken,
    expiresIn: 3600,
    account: {
      id: accountId,
      role: "member" as const,
      displayName: "Linh",
      avatarUrl: null,
    },
  };
}

function snapshot(
  progressRevision: number,
  overrides: Partial<AgentRun> = {},
): AgentRun {
  return {
    runId,
    inputRevision: 1,
    progressRevision,
    state: "processing",
    phase: "proposal",
    milestone: "findingCandidates",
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

const progress = (run: unknown, id: number | string) =>
  `id: ${id}\nevent: progress\ndata: ${JSON.stringify(run)}\n\n`;
const event = (revision: number) => progress(snapshot(revision), revision);
const heartbeat = ": heartbeat\n\n";
const encoder = new TextEncoder();

/** A request whose body the test writes; aborting it errors the body. */
function openStream() {
  let controller!: ReadableStreamDefaultController<Uint8Array>;
  const body = new ReadableStream<Uint8Array>({
    start(value) {
      controller = value;
    },
  });
  const requests: { url: string; init: RequestInit }[] = [];
  const attempt = (action: () => void) => {
    try {
      action();
    } catch {
      // The reader has already closed the request.
    }
  };
  const fail = (error: unknown) => attempt(() => controller.error(error));
  const fetchImpl: typeof fetch = async (url, init = {}) => {
    requests.push({ url: String(url), init });
    init.signal?.addEventListener("abort", () =>
      fail(new DOMException("Aborted", "AbortError")),
    );
    return new Response(body, {
      headers: { "Content-Type": "text/event-stream" },
    });
  };
  return {
    fetchImpl,
    requests,
    fail,
    send: (chunk: string | Uint8Array) =>
      attempt(() =>
        controller.enqueue(
          typeof chunk === "string" ? encoder.encode(chunk) : chunk,
        ),
      ),
    close: () => attempt(() => controller.close()),
    closed: () => requests[0]?.init.signal?.aborted,
  };
}

function follow(fetchImpl?: typeof fetch) {
  const { client, sessionManager } = signedInClient(fetchImpl);
  const delivered: AgentRun[] = [];
  const settled: { end?: string; error?: unknown } = {};
  const caller = new AbortController();
  const done = streamAgentRunProgress(client, sessionId, runId, {
    locale: "vi",
    signal: caller.signal,
    onProgress: (run) => delivered.push(run),
  }).then(
    (end) => {
      settled.end = end;
    },
    (error: unknown) => {
      settled.error = error;
    },
  );
  return { delivered, settled, caller, done, sessionManager };
}

/** Lets pending reads run without moving the clock. */
const flush = () => vi.advanceTimersByTimeAsync(0);
const wait = (ms: number) => vi.advanceTimersByTimeAsync(ms);
const revisions = (runs: AgentRun[]) => runs.map((r) => r.progressRevision);

describe("Agent progress stream", () => {
  beforeEach(() => {
    vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("asks for events with the token in the header, never in the URL", async () => {
    const stream = openStream();
    const { settled } = follow(stream.fetchImpl);
    await flush();
    stream.close();
    await flush();

    expect(stream.requests.map((r) => r.url)).toEqual([eventsUrl]);
    const { init } = stream.requests[0]!;
    const headers = new Headers(init.headers);
    expect({
      method: init.method,
      accept: headers.get("Accept"),
      authorization: headers.get("Authorization"),
      language: headers.get("Accept-Language"),
    }).toEqual({
      method: "GET",
      accept: "text/event-stream",
      authorization: "Bearer member-token",
      language: "vi",
    });
    expect(settled).toEqual({ end: "ended" });
  });

  it("delivers each progress event and nothing else", async () => {
    const stream = openStream();
    const { delivered, settled } = follow(stream.fetchImpl);
    const paused = snapshot(2, {
      state: "awaitingConfirmation",
      proposalAvailable: true,
      selectionRevision: 1,
    });
    stream.send(event(1) + heartbeat);
    stream.send(`id: 9\nevent: other\ndata: ${JSON.stringify(paused)}\n\n`);
    stream.send(`id: 9\ndata: ${JSON.stringify(paused)}\n\n`);
    stream.send(progress(paused, 2));
    stream.close();
    await flush();

    expect(delivered).toEqual([snapshot(1), paused]);
    expect(settled).toEqual({ end: "ended" });
  });

  it("joins an event split between chunks and inside a character", async () => {
    const stream = openStream();
    const { delivered } = follow(stream.fetchImpl);
    const failed = snapshot(3, {
      state: "failed",
      outcome: { code: "x", message: "Đã dừng.", severity: "error" },
    });
    const bytes = encoder.encode(progress(failed, 3));
    // Between the two bytes of "Đ".
    const split = bytes.indexOf(0xc4) + 1;
    stream.send(bytes.slice(0, split));
    await flush();
    stream.send(bytes.slice(split));
    await flush();

    expect(delivered).toEqual([failed]);
  });

  it.each([
    ["data that is not JSON", "id: 2\nevent: progress\ndata: {\n\n"],
    ["data that fails the schema", progress({ runId }, 2)],
    ["an id that differs from the revision", progress(snapshot(2), 3)],
    [
      "an event without an id",
      `event: progress\ndata: ${JSON.stringify(snapshot(2))}\n\n`,
    ],
  ])("ends as unreadable on %s", async (_name, bad) => {
    const stream = openStream();
    const { delivered, settled } = follow(stream.fetchImpl);
    stream.send(event(1) + bad + event(3));
    await flush();

    expect(revisions(delivered)).toEqual([1]);
    expect(settled).toEqual({ end: "unreadable" });
    expect(stream.closed()).toBe(true);
  });

  it.each([
    ["LF", heartbeat + event(1)],
    ["CRLF", (heartbeat + event(1)).replaceAll("\n", "\r\n")],
  ])("reports a normal end after a blank line (%s)", async (_name, text) => {
    const stream = openStream();
    const { delivered, settled } = follow(stream.fetchImpl);
    stream.send(text);
    stream.close();
    await flush();

    expect(revisions(delivered)).toEqual([1]);
    expect(settled).toEqual({ end: "ended" });
  });

  it.each([
    ["in the middle of a line", "id: 2\nevent: prog"],
    ["before the blank line", event(2).slice(0, -1)],
    ["before the CRLF blank line", "id: 2\r\nevent: progress\r\n"],
  ])("reports an interruption when a body stops %s", async (_name, tail) => {
    const stream = openStream();
    const { delivered, settled } = follow(stream.fetchImpl);
    stream.send(event(1) + tail);
    stream.close();
    await flush();

    expect(revisions(delivered)).toEqual([1]);
    expect(settled).toEqual({ end: "interrupted" });
  });

  it("reports an interruption when reading fails", async () => {
    const stream = openStream();
    const { delivered, settled } = follow(stream.fetchImpl);
    stream.send(event(1));
    await flush();
    stream.fail(new TypeError("network error"));
    await flush();

    expect(revisions(delivered)).toEqual([1]);
    expect(settled).toEqual({ end: "interrupted" });
  });

  it("reports an interruption when the request cannot be sent", async () => {
    const fetchImpl = vi.fn<typeof fetch>(async () => {
      throw new TypeError("Failed to fetch");
    });
    const { settled } = follow(fetchImpl);
    await flush();

    expect(fetchImpl).toHaveBeenCalledTimes(1);
    expect(settled).toEqual({ end: "interrupted" });
  });

  it("stops reading and reports nothing more once aborted", async () => {
    const stream = openStream();
    const { delivered, settled, caller } = follow(stream.fetchImpl);
    stream.send(event(1));
    await flush();
    caller.abort();
    stream.send(event(2));
    await flush();

    expect(revisions(delivered)).toEqual([1]);
    expect(settled.error).toBe(caller.signal.reason);
    expect(settled.end).toBeUndefined();
    expect(stream.closed()).toBe(true);
  });

  it("delivers nothing after the listener aborts", async () => {
    const stream = openStream();
    const { client } = signedInClient(stream.fetchImpl);
    const caller = new AbortController();
    const delivered: number[] = [];
    const end = vi.fn();
    void streamAgentRunProgress(client, sessionId, runId, {
      locale: "vi",
      signal: caller.signal,
      onProgress: (run) => {
        delivered.push(run.progressRevision);
        caller.abort();
      },
    }).then(end, () => {});
    stream.send(event(1) + event(2));
    await flush();

    expect(delivered).toEqual([1]);
    expect(end).not.toHaveBeenCalled();
  });

  it("sends nothing for a signal that is already aborted", async () => {
    const stream = openStream();
    const { client } = signedInClient(stream.fetchImpl);
    let failure: unknown;
    void streamAgentRunProgress(client, sessionId, runId, {
      locale: "vi",
      signal: AbortSignal.abort(),
      onProgress: () => {},
    }).catch((error: unknown) => {
      failure = error;
    });
    await flush();

    expect(stream.requests).toEqual([]);
    expect(failure).toMatchObject({ name: "AbortError" });
  });

  it("reports a stall after 45 seconds of silence and closes", async () => {
    const stream = openStream();
    const { settled } = follow(stream.fetchImpl);
    await wait(44_999);
    expect(settled).toEqual({});
    expect(stream.closed()).toBe(false);
    await wait(1);

    expect(settled).toEqual({ end: "stalled" });
    expect(stream.closed()).toBe(true);
  });

  it.each([
    ["a heartbeat", heartbeat],
    ["a progress event", event(1)],
    ["an event of another type", "event: other\ndata: {}\n\n"],
  ])("waits another 45 seconds after %s", async (_name, sign) => {
    const stream = openStream();
    const { settled } = follow(stream.fetchImpl);
    await wait(30_000);
    stream.send(sign);
    await flush();
    await wait(44_999);
    expect(settled).toEqual({});
    await wait(1);

    expect(settled).toEqual({ end: "stalled" });
  });

  it("does not count part of a line as a sign of life", async () => {
    const stream = openStream();
    const { settled } = follow(stream.fetchImpl);
    await wait(30_000);
    stream.send("id: 1\nevent: prog");
    await wait(15_000);

    expect(settled).toEqual({ end: "stalled" });
  });

  it("reports a stall when no response arrives", async () => {
    const fetchImpl = vi.fn<typeof fetch>(
      (_url, init) =>
        new Promise((_resolve, reject) => {
          init?.signal?.addEventListener("abort", () =>
            reject(new DOMException("Aborted", "AbortError")),
          );
        }),
    );
    const { settled } = follow(fetchImpl);
    await wait(45_000);

    expect(fetchImpl).toHaveBeenCalledTimes(1);
    expect(settled).toEqual({ end: "stalled" });
  });
});

describe("Agent progress stream access", () => {
  const refusal = (status: number, type: string, headers = {}) =>
    HttpResponse.json(
      {
        type: `urn:tripmind:problem:${type}`,
        title: "Problem",
        status,
        detail: "Problem",
      },
      { status, headers },
    );
  const unauthenticated = () => refusal(401, "invalid-access-token");

  /** Answers the stream requests in turn and counts both kinds of call. */
  function serve(
    answers: (() => Response)[],
    renewal: () => Response = () => refusal(401, "renewal-rejected"),
  ) {
    const tokens: (string | null)[] = [];
    const counts = { renewals: 0 };
    server.use(
      http.get(eventsUrl, ({ request }) => {
        tokens.push(request.headers.get("Authorization"));
        return answers[Math.min(tokens.length, answers.length) - 1]!();
      }),
      http.post(`${api}/accounts/session/renewal`, () => {
        counts.renewals += 1;
        return renewal();
      }),
    );
    return { tokens, counts };
  }

  const renewed = () => HttpResponse.json(session("new-token"));
  const streamed = () =>
    new HttpResponse(event(1), {
      headers: { "Content-Type": "text/event-stream" },
    });

  async function outcome() {
    const { done, settled, delivered } = follow();
    await done;
    const problem =
      settled.error === undefined
        ? null
        : describePlanningProblem(settled.error);
    return { end: settled.end, problem, delivered };
  }

  it("renews an expired token once and streams with the new one", async () => {
    const { tokens, counts } = serve([unauthenticated, streamed], renewed);

    const { end, delivered } = await outcome();

    expect(tokens).toEqual(["Bearer member-token", "Bearer new-token"]);
    expect(counts.renewals).toBe(1);
    expect(revisions(delivered)).toEqual([1]);
    expect(end).toBe("ended");
  });

  it.each([
    ["a second 401", renewed, 2],
    ["a failed renewal", undefined, 1],
    [
      "a renewal for another account",
      () => HttpResponse.json(session("other", "member-2")),
      1,
    ],
  ])("stops as unauthenticated on %s", async (_name, renewal, attempts) => {
    const { tokens, counts } = serve([unauthenticated], renewal);

    const { problem } = await outcome();

    expect(problem).toEqual({ kind: "unauthenticated" });
    expect(tokens).toHaveLength(attempts);
    expect(counts.renewals).toBe(1);
  });

  it.each([
    [403, "access-denied", { kind: "accessDenied" }],
    [404, "planning-session-not-found", { kind: "sessionNotFound" }],
    [404, "agent-run-not-found", { kind: "runNotFound" }],
  ])("reports %i %s without another attempt", async (status, type, kind) => {
    const { tokens, counts } = serve([() => refusal(status, type)]);

    const { problem } = await outcome();

    expect(problem).toEqual(kind);
    expect(tokens).toHaveLength(1);
    expect(counts.renewals).toBe(0);
  });

  it.each([
    ["with its Retry-After", { "Retry-After": "30" }, 30],
    ["without Retry-After", {}, null],
  ])(
    "reports an unavailable stream %s",
    async (_name, headers, retryAfterSeconds) => {
      const { tokens } = serve([
        () => refusal(503, "agent-stream-unavailable", headers),
      ]);

      const { problem } = await outcome();

      expect(problem).toEqual({
        kind: "agentStreamUnavailable",
        retryAfterSeconds,
      });
      expect(tokens).toHaveLength(1);
    },
  );
});
