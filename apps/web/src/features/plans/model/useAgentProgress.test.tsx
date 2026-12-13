import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider, useLocale } from "@/shared/i18n";
import { plannerSessionId } from "../../../../tests/support/plans";
import {
  proposalRun,
  proposalRunId,
} from "../../../../tests/support/proposalFixtures";
import { agentRunSchema, type AgentRun } from "../api/agentRunSchemas";
import { plansQueryKeys } from "../api/plansApi";
import { useAgentProgress } from "./useAgentProgress";
import { useAgentRun } from "./useAgentRun";

const accountId = "member-1";
const api = "http://127.0.0.1:8080";
const encoder = new TextEncoder();

const snapshot = (
  progressRevision: number,
  overrides: Record<string, unknown> = {},
): AgentRun =>
  agentRunSchema.parse(
    proposalRun({
      progressRevision,
      state: "processing",
      milestone: "findingCandidates",
      proposalAvailable: false,
      selectionRevision: null,
      ...overrides,
    }),
  );

const session = (accessToken: string) => ({
  outcome: "signedIn" as const,
  accessToken,
  expiresIn: 3600,
  account: {
    id: accountId,
    role: "member" as const,
    displayName: "Linh",
    avatarUrl: null,
  },
});

const json = (body: unknown, status = 200, headers: HeadersInit = {}) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json", ...headers },
  });

const refusal = (status: number, type: string, headers: HeadersInit = {}) =>
  json(
    {
      type: `urn:tripmind:problem:${type}`,
      title: "Problem",
      status,
      detail: "Problem",
    },
    status,
    headers,
  );

interface Stream {
  token: string | null;
  language: string | null;
  url: string;
  signal: AbortSignal;
  send: (run: AgentRun) => void;
  write: (text: string) => void;
  close: () => void;
  fail: () => void;
}

/** The run operations of a server whose every answer the test decides. */
function backend() {
  const state = {
    streams: [] as Stream[],
    reads: 0,
    renewals: 0,
    writes: [] as string[],
    run: (): Response | Promise<Response> => json(snapshot(1)),
    /** Refusals that answer the next stream requests. */
    refuse: [] as (() => Response)[],
    renew: (): Response => refusal(401, "renewal-rejected"),
    refused: 0,
  };

  const open = (url: string, init: RequestInit): Response => {
    let controller!: ReadableStreamDefaultController<Uint8Array>;
    const body = new ReadableStream<Uint8Array>({
      start(value) {
        controller = value;
      },
    });
    const attempt = (action: () => void) => {
      try {
        action();
      } catch {
        // The reader has already closed the request.
      }
    };
    const signal = init.signal!;
    signal.addEventListener("abort", () =>
      attempt(() =>
        controller.error(new DOMException("Aborted", "AbortError")),
      ),
    );
    const headers = new Headers(init.headers);
    const write = (text: string) =>
      attempt(() => controller.enqueue(encoder.encode(text)));
    state.streams.push({
      url,
      signal,
      token: headers.get("Authorization"),
      language: headers.get("Accept-Language"),
      write,
      send: (run) =>
        write(
          `id: ${run.progressRevision}\nevent: progress\ndata: ${JSON.stringify(run)}\n\n`,
        ),
      close: () => attempt(() => controller.close()),
      fail: () => attempt(() => controller.error(new TypeError("lost"))),
    });
    return new Response(body, {
      headers: { "Content-Type": "text/event-stream" },
    });
  };

  const fetchImpl: typeof fetch = async (input, init = {}) => {
    const url = String(input);
    const method = init.method ?? "GET";
    if (url.endsWith("/accounts/session/renewal")) {
      state.renewals += 1;
      return state.renew();
    }
    if (method !== "GET") {
      state.writes.push(`${method} ${url}`);
      return refusal(500, "internal-error");
    }
    if (url.endsWith("/events")) {
      const refuse = state.refuse.shift();
      if (refuse) {
        state.refused += 1;
        return refuse();
      }
      return open(url, init);
    }
    state.reads += 1;
    return state.run();
  };

  return { state, fetchImpl };
}

let server: ReturnType<typeof backend>;

/** Runs the clock forward and lets the answers that follow be handled. */
async function pass(ms = 0) {
  await act(() => vi.advanceTimersByTimeAsync(ms));
  await act(() => vi.advanceTimersByTimeAsync(0));
}

async function follow({
  initial = snapshot(1),
  isCurrent = () => true,
}: { initial?: AgentRun; isCurrent?: () => boolean } = {}) {
  server.state.run = () => json(initial);
  const sessionManager = createSessionManager({
    baseUrl: api,
    fetchImpl: server.fetchImpl,
  });
  sessionManager.setSession(session("member-token"));
  const client = createHttpClient({
    baseUrl: api,
    sessionManager,
    fetchImpl: server.fetchImpl,
  });
  const queries = new QueryClient();
  const hook = renderHook(
    () => {
      const { setLocale } = useLocale();
      const run = useAgentRun({
        client,
        accountId,
        sessionId: plannerSessionId,
        runId: proposalRunId,
      });
      const progress = useAgentProgress({
        client,
        accountId,
        sessionId: plannerSessionId,
        runId: proposalRunId,
        run,
        isCurrent,
      });
      return { run, progress, setLocale };
    },
    {
      wrapper: ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={queries}>
          <LocaleProvider>{children}</LocaleProvider>
        </QueryClientProvider>
      ),
    },
  );
  await pass();
  const cached = (locale: "vi" | "en" = "vi") =>
    queries.getQueryData<AgentRun>(
      plansQueryKeys.run(accountId, plannerSessionId, proposalRunId, locale),
    );
  return { ...hook, queries, cached };
}

const stream = (index: number) => {
  const found = server.state.streams[index];
  if (!found) throw new Error(`No stream ${index}`);
  return found;
};
const opened = () => server.state.streams.length;
const reads = () => server.state.reads;

/** Ends `count` connections in turn without any new progress. */
async function closeStreams(count: number) {
  for (let closed = 0; closed < count; closed++) {
    stream(opened() - 1).close();
    await pass();
  }
}

/** Asserts that the next read comes after `seconds`, not a moment before. */
async function readsAfter(seconds: number) {
  const before = reads();
  await pass(seconds * 1000 - 1);
  expect(reads()).toBe(before);
  await pass(1);
  expect(reads()).toBe(before + 1);
}

/** Five more minutes send nothing at all. */
async function quiet() {
  const before = [opened(), reads(), server.state.renewals];
  await pass(300_000);
  expect([opened(), reads(), server.state.renewals]).toEqual(before);
}

beforeEach(() => {
  localStorage.clear();
  server = backend();
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
});

afterEach(() => {
  // Following only reads: it never starts or changes a run.
  expect(server.state.writes).toEqual([]);
  vi.useRealTimers();
});

describe("following an active run", () => {
  it.each(["queued", "processing"])(
    "opens one stream for a %s run in the interface language",
    async (state) => {
      await follow({ initial: snapshot(1, { state }) });

      expect(opened()).toBe(1);
      expect(stream(0).url).toContain(`/agent-runs/${proposalRunId}/events`);
      expect(stream(0).language).toBe("vi");
    },
  );

  it("keeps one stream while the run advances", async () => {
    const { result } = await follow({
      initial: snapshot(1, { state: "queued" }),
    });
    for (const revision of [2, 3, 4]) {
      stream(0).send(snapshot(revision));
      await pass();
    }

    expect(result.current.run.data).toEqual(snapshot(4));
    expect(opened()).toBe(1);
    expect(reads()).toBe(1);
  });

  it.each([
    "awaitingConfirmation",
    "completed",
    "limited",
    "failed",
    "cancelled",
  ])("stops on a streamed %s state", async (state) => {
    const { result } = await follow();
    stream(0).send(snapshot(2, { state }));
    stream(0).close();
    await pass();

    expect(result.current.run.data?.state).toBe(state);
    expect(stream(0).signal.aborted).toBe(true);
    expect(reads()).toBe(1);
    await quiet();
  });

  it.each(["awaitingConfirmation", "completed"])(
    "opens no stream for a run that is %s",
    async (state) => {
      await follow({ initial: snapshot(1, { state }) });

      await quiet();
      expect(opened()).toBe(0);
    },
  );

  it("follows again when a paused run is queued again", async () => {
    const { result } = await follow({
      initial: snapshot(1, { state: "awaitingConfirmation" }),
    });
    server.state.run = () => json(snapshot(2, { state: "queued" }));
    act(() => result.current.progress.checkNow());
    await pass();

    expect(opened()).toBe(1);
  });

  it("closes the stream when the view closes", async () => {
    const { unmount } = await follow();

    unmount();
    await pass();

    expect(stream(0).signal.aborted).toBe(true);
    await quiet();
  });

  it("reconnects in the new language after a locale change", async () => {
    const { result } = await follow();
    act(() => result.current.setLocale("en"));
    await pass();

    expect(stream(0).signal.aborted).toBe(true);
    expect(opened()).toBe(2);
    expect(stream(1).language).toBe("en");
    // The change is not a failed connection: three more still reconnect.
    await closeStreams(2);
    expect(opened()).toBe(4);
  });
});

describe("applying streamed snapshots", () => {
  it.each([
    ["a duplicate", snapshot(3, { milestone: "checkingSchedule" })],
    ["an older one", snapshot(2, { milestone: "checkingSchedule" })],
    [
      "another run's",
      snapshot(9, { runId: "99999999-1d2f-4a6b-8c0e-2f4a6c8e0b13" }),
    ],
  ])("changes nothing for %s", async (_name, ignored) => {
    const { cached } = await follow({ initial: snapshot(3) });
    stream(0).send(ignored);
    await pass();
    expect(cached()).toEqual(snapshot(3));

    stream(0).send(snapshot(4));
    await pass();
    expect(cached()).toEqual(snapshot(4));
  });

  it("drops a snapshot that arrives after the session ended", async () => {
    let current = true;
    const { cached, queries } = await follow({ isCurrent: () => current });

    // Signing out clears the cache while the stream is still open.
    current = false;
    queries.clear();
    stream(0).send(snapshot(2));
    await pass();

    expect(cached()).toBeUndefined();
  });

  it("is not undone by a read sent before it", async () => {
    const { result, cached } = await follow();
    let answer!: (response: Response) => void;
    server.state.run = () =>
      new Promise<Response>((resolve) => {
        answer = resolve;
      });
    act(() => result.current.progress.checkNow());
    await pass();

    stream(0).send(snapshot(5));
    await pass();
    answer(json(snapshot(1)));
    await pass();

    expect(cached()).toEqual(snapshot(5));
  });
});

describe("recovering an interrupted stream", () => {
  const stalled = () => pass(45_000);

  it.each([
    ["an interruption", () => stream(0).fail()],
    [
      "an unreadable event",
      () => stream(0).write("id: 2\nevent: progress\ndata: {\n\n"),
    ],
    [
      "an unreadable id",
      () => stream(0).write("id: 1\nevent: progress\ndata: {}\n\n"),
    ],
    ["a stall", stalled],
    ["a normal close", () => stream(0).close()],
  ])("reads the run and reconnects after %s", async (_name, end) => {
    await follow();
    await end();
    await pass();

    expect(reads()).toBe(2);
    expect(opened()).toBe(2);
  });

  it("does not reconnect when the run is no longer active", async () => {
    const { result } = await follow();
    server.state.run = () => json(snapshot(2, { state: "completed" }));
    await closeStreams(1);

    expect(result.current.run.data?.state).toBe("completed");
    expect(opened()).toBe(1);
    await quiet();
  });

  it("polls after three failed connections, backing off to 30 seconds", async () => {
    await follow();
    await closeStreams(3);
    expect(opened()).toBe(3);
    expect(reads()).toBe(4);

    for (const seconds of [2, 4, 8, 16, 30, 30]) await readsAfter(seconds);
    expect(opened()).toBe(3);
  });

  it("counts failures again after a connection brings progress", async () => {
    await follow();
    await closeStreams(2);
    stream(2).send(snapshot(2));
    await pass();
    await closeStreams(3);
    expect(opened()).toBe(6);

    await closeStreams(1);
    expect(opened()).toBe(6);
  });

  it("waits for Retry-After before it reconnects", async () => {
    server.state.refuse = [
      () => refusal(503, "agent-stream-unavailable", { "Retry-After": "10" }),
    ];
    await follow();
    expect(server.state.refused).toBe(1);
    expect(reads()).toBe(2);

    await pass(9_999);
    expect(opened()).toBe(0);
    await pass(1);
    expect(opened()).toBe(1);
  });

  it("waits for Retry-After before the first poll only", async () => {
    await follow();
    server.state.refuse = [
      () => refusal(503, "agent-stream-unavailable"),
      () => refusal(503, "agent-stream-unavailable", { "Retry-After": "10" }),
    ];
    await closeStreams(1);

    expect(server.state.refused).toBe(2);
    await readsAfter(10);
    await readsAfter(4);
  });

  it("waits for the Retry-After of a failed poll", async () => {
    await follow();
    await closeStreams(3);
    server.state.run = () =>
      refusal(503, "places-unavailable", { "Retry-After": "20" });
    await readsAfter(2);

    await readsAfter(20);
  });

  it("reads at once on a manual check and starts the schedule over", async () => {
    const { result } = await follow();
    await closeStreams(3);
    await readsAfter(2);
    await readsAfter(4);
    const before = reads();

    act(() => result.current.progress.checkNow());
    await pass();

    expect(reads()).toBe(before + 1);
    await readsAfter(2);
    await readsAfter(4);
  });

  it("stops polling when the run ends", async () => {
    await follow();
    await closeStreams(3);
    server.state.run = () => json(snapshot(2, { state: "limited" }));
    await readsAfter(2);

    await quiet();
  });

  it("keeps recovering when a read fails", async () => {
    await follow();
    server.state.run = () => refusal(500, "internal-error");
    await closeStreams(3);
    expect(opened()).toBe(3);

    await readsAfter(2);
  });
});

describe("losing access while following", () => {
  it("renews the session through the read and reconnects the same run", async () => {
    await follow();
    server.state.run = () =>
      server.state.renewals === 0
        ? refusal(401, "invalid-access-token")
        : json(snapshot(1));
    server.state.renew = () => json(session("new-token"));
    await closeStreams(1);

    expect(server.state.renewals).toBe(1);
    expect(opened()).toBe(2);
    expect(stream(1).token).toBe("Bearer new-token");
    expect(stream(1).url).toBe(stream(0).url);
  });

  it.each([
    ["renewal fails", 401, "invalid-access-token"],
    ["access is denied", 403, "access-denied"],
    ["the run is gone", 404, "agent-run-not-found"],
    ["the session is gone", 404, "planning-session-not-found"],
  ])("stops for good when %s", async (_name, status, type) => {
    await follow();
    server.state.run = () => refusal(status, type);
    await closeStreams(1);

    expect(opened()).toBe(1);
    await quiet();
  });

  it("does not reconnect when signing out cancels the read", async () => {
    let current = true;
    await follow({ isCurrent: () => current });
    // The cancelled read answers with the snapshot shown before.
    server.state.run = () => {
      current = false;
      return json(snapshot(1));
    };
    await closeStreams(1);

    expect(opened()).toBe(1);
    await quiet();
  });

  it("lets the read decide after the stream itself is refused", async () => {
    server.state.refuse = [() => refusal(403, "access-denied")];
    const { result } = await follow();

    expect(server.state.refused).toBe(1);
    expect(reads()).toBe(2);
    expect(result.current.run.error).toBeNull();
    expect(opened()).toBe(1);
  });
});
