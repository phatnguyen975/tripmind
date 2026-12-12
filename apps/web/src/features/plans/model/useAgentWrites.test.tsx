import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { api, plannerSessionId } from "../../../../tests/support/plans";
import {
  proposal,
  proposalRun,
  proposalRunId,
  travelers,
} from "../../../../tests/support/proposalFixtures";
import { server } from "../../../../tests/support/server";
import { agentProposalSchema, agentRunSchema } from "../api/agentRunSchemas";
import { plansQueryKeys } from "../api/plansApi";
import { useAgentConfirmation } from "./useAgentConfirmation";
import { useAgentSelection } from "./useAgentSelection";

const accountId = "member-1";
const runUrl = `${api}/planning-sessions/${plannerSessionId}/agent-runs/${proposalRunId}`;
const runKey = plansQueryKeys.run(
  accountId,
  plannerSessionId,
  proposalRunId,
  "vi",
);
const proposalKey = plansQueryKeys.proposal(
  accountId,
  plannerSessionId,
  proposalRunId,
);

function httpClient() {
  const sessionManager = createSessionManager({ baseUrl: api });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "member-token",
    expiresIn: 3600,
    account: {
      id: accountId,
      role: "member",
      displayName: "Linh",
      avatarUrl: null,
    },
  });
  return createHttpClient({ baseUrl: api, sessionManager });
}

const snapshot = (overrides: Record<string, unknown> = {}) =>
  agentRunSchema.parse(proposalRun(overrides));

const readProposal = (selectionRevision = 1) => {
  const body = proposal(travelers(3));
  body.selection!.selectionRevision = selectionRevision;
  return agentProposalSchema.parse(body);
};

const shownSelection = (queries: QueryClient) => {
  const shown =
    queries.getQueryData<ReturnType<typeof readProposal>>(proposalKey);
  return shown?.kind === "complete" ? shown.selection : undefined;
};

/** A promise the test settles, to hold a response. */
function gate() {
  let open!: () => void;
  const passed = new Promise<void>((resolve) => {
    open = resolve;
  });
  return { open, passed };
}

/** Holds the confirmation until `open`, then answers with `overrides`. */
function serveConfirmation(overrides: Record<string, unknown> = {}) {
  const answer = gate();
  server.use(
    http.post(`${runUrl}/confirmation`, async () => {
      await answer.passed;
      return HttpResponse.json(
        proposalRun({ progressRevision: 4, state: "queued", ...overrides }),
        { status: 202 },
      );
    }),
  );
  return answer;
}

function renderWrite<T>(
  useWrite: (options: Parameters<typeof useAgentConfirmation>[0]) => T,
  isCurrent: () => boolean = () => true,
) {
  localStorage.clear();
  const queries = new QueryClient();
  const callbacks = {
    onSessionProblem: vi.fn(),
    onReload: vi.fn(async () => true),
    onRefused: vi.fn(async () => undefined),
    onGone: vi.fn(),
    onConfirmed: vi.fn(),
  };
  const hook = renderHook(
    () =>
      useWrite({
        client: httpClient(),
        accountId,
        sessionId: plannerSessionId,
        runId: proposalRunId,
        writingRef: { current: false },
        isCurrent,
        ...callbacks,
      }),
    {
      wrapper: ({ children }: { children: ReactNode }) => (
        <QueryClientProvider client={queries}>
          <LocaleProvider>{children}</LocaleProvider>
        </QueryClientProvider>
      ),
    },
  );
  return { ...hook, queries, ...callbacks };
}

describe("a write answered after the session ended", () => {
  it("caches nothing from a confirmation", async () => {
    let current = true;
    const answer = serveConfirmation();
    const { result, queries, onConfirmed } = renderWrite(
      useAgentConfirmation,
      () => current,
    );

    act(() => void result.current.confirm(1));
    // Signing out clears the cache while the request is in flight.
    current = false;
    queries.clear();
    answer.open();

    await waitFor(() => expect(result.current.pending).toBe(false));
    expect(queries.getQueryData(runKey)).toBeUndefined();
    expect(onConfirmed).not.toHaveBeenCalled();
  });

  it("caches nothing when the session ends while older reads are cancelled", async () => {
    const isCurrent = vi.fn().mockReturnValueOnce(true).mockReturnValue(false);
    serveConfirmation().open();
    const { result, queries } = renderWrite(useAgentConfirmation, isCurrent);

    await act(() => result.current.confirm(1));

    expect(queries.getQueryData(runKey)).toBeUndefined();
  });

  it("does not report a stored choice", async () => {
    let current = true;
    const answer = gate();
    server.use(
      http.put(`${runUrl}/selection`, async () => {
        await answer.passed;
        return HttpResponse.json({
          selectionRevision: 2,
          pinnedPlaceIds: ["p001"],
          removedPlaceIds: [],
          confirmed: false,
        });
      }),
    );
    const onStored = vi.fn();
    const { result } = renderWrite(
      (options) => useAgentSelection({ ...options, onStored }),
      () => current,
    );
    const read = readProposal();

    act(() => void result.current.choose("pin", "p001", read.selection!));
    current = false;
    answer.open();

    await waitFor(() => expect(result.current.pending).toBe(false));
    expect(onStored).not.toHaveBeenCalled();
  });
});

describe("an answer that no longer matches what is shown", () => {
  it("keeps a newer run snapshot than the confirmation returned", async () => {
    serveConfirmation({ progressRevision: 2 }).open();
    const { result, queries } = renderWrite(useAgentConfirmation);
    queries.setQueryData(runKey, snapshot({ progressRevision: 3 }));

    await act(() => result.current.confirm(1));

    expect(queries.getQueryData(runKey)).toEqual(
      snapshot({ progressRevision: 3 }),
    );
  });

  it("does not let a read sent before the answer replace it", async () => {
    const read = gate();
    serveConfirmation().open();
    const { result, queries } = renderWrite(useAgentConfirmation);
    queries.setQueryData(runKey, snapshot());
    const earlier = queries
      .fetchQuery({
        queryKey: runKey,
        queryFn: async () => {
          await read.passed;
          return snapshot();
        },
        staleTime: 0,
      })
      .catch(() => undefined);

    await act(() => result.current.confirm(1));
    read.open();
    await earlier;

    expect(queries.getQueryData(runKey)).toEqual(
      snapshot({ progressRevision: 4, state: "queued" }),
    );
  });

  it.each([
    ["the run reports another revision", 1, 2],
    ["the shown selection moved on", 2, 1],
  ])(
    "leaves the selection unconfirmed when %s",
    async (_name, shownRevision, answeredRevision) => {
      serveConfirmation({ selectionRevision: answeredRevision }).open();
      const { result, queries } = renderWrite(useAgentConfirmation);
      queries.setQueryData(proposalKey, readProposal(shownRevision));

      await act(() => result.current.confirm(1));

      expect(shownSelection(queries)?.confirmed).toBe(false);
    },
  );
});
