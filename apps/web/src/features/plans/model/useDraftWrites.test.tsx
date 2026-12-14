import { act, renderHook, waitFor } from "@testing-library/react";
import { delay, http, HttpResponse } from "msw";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import {
  api,
  linh,
  plannerSession,
  problem,
} from "../../../../tests/support/plans";
import { server } from "../../../../tests/support/server";
import {
  planningSessionSchema,
  type PlanningSession,
} from "../api/planningSchemas";
import { changePlanningInputs, replacePlanningDraft } from "../api/plansApi";
import { toDraftRequest, toEditableItinerary } from "./draftEdits";
import { useDraftWrites, type DraftWrite } from "./useDraftWrites";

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

const parse = (body: unknown) => planningSessionSchema.parse(body);

/**
 * Renders the coordinator for a page that shows each stored response at
 * once, unless `show` is false.
 */
function renderWrites(session: PlanningSession, { show = true } = {}) {
  const onClosed = vi.fn();
  const onSessionProblem = vi.fn();
  const onStored = vi.fn((next: PlanningSession) => {
    if (show) hook.rerender({ shown: next });
  });
  const hook = renderHook(
    ({ shown }: { shown: PlanningSession }) =>
      useDraftWrites({
        session: shown,
        onStored,
        onClosed,
        onSessionProblem,
        isCurrent: () => true,
      }),
    { initialProps: { shown: session } },
  );
  return { ...hook, onStored, onClosed, onSessionProblem };
}

const putDraft: DraftWrite = {
  send: (current) =>
    replacePlanningDraft(
      client(),
      current.sessionId,
      toDraftRequest(
        current.draft.draftRevision,
        toEditableItinerary(current.draft),
      ),
      "vi",
    ),
  focusKey: "stop:2026-12-12:0:start",
  message: "Saved.",
};

const patchParticipants: DraftWrite = {
  send: (current) =>
    changePlanningInputs(
      client(),
      current.sessionId,
      { inputRevision: current.inputRevision, participantIds: [linh] },
      "vi",
    ),
  focusKey: "participants",
  message: "Participants updated.",
};

describe("useDraftWrites", () => {
  it("runs one write at a time and builds the next from the previous response", async () => {
    const order: string[] = [];
    let patchBody: unknown;
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async () => {
        order.push("put:start");
        await delay(50);
        order.push("put:end");
        // A distinctive input revision proves where the PATCH took it from.
        return HttpResponse.json(
          plannerSession({
            scope: "group",
            inputRevision: 7,
            draftRevision: 5,
          }),
        );
      }),
      http.patch(`${api}/planning-sessions/:id`, async ({ request }) => {
        order.push("patch");
        patchBody = await request.json();
        return HttpResponse.json(
          plannerSession({
            scope: "group",
            inputRevision: 8,
            draftRevision: 6,
          }),
        );
      }),
    );
    const { result, onStored } = renderWrites(
      parse(plannerSession({ scope: "group", inputRevision: 2 })),
    );

    act(() => {
      void result.current.submit(putDraft);
      void result.current.submit(patchParticipants);
    });
    expect(result.current.busy).toBe(true);
    expect(result.current.isBusy()).toBe(true);

    await waitFor(() => expect(result.current.busy).toBe(false));
    expect(order).toEqual(["put:start", "put:end", "patch"]);
    expect(patchBody).toEqual({ inputRevision: 7, participantIds: [linh] });
    expect(onStored).toHaveBeenCalledTimes(2);
    expect(onStored.mock.lastCall?.[0].inputRevision).toBe(8);
    expect(result.current.focusRequest?.key).toBe("participants");
    expect(result.current.announcement?.message).toBe("Participants updated.");
  });

  it("reports a stale revision and skips writes queued behind it", async () => {
    let patches = 0;
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("planning-revision-stale", 409, {
          currentInputRevision: 1,
          currentDraft: { draftRevision: 5, itinerary: [] },
        }),
      ),
      http.patch(`${api}/planning-sessions/:id`, () => {
        patches += 1;
        return HttpResponse.json(plannerSession({ scope: "group" }));
      }),
    );
    const { result, onStored } = renderWrites(
      parse(plannerSession({ scope: "group" })),
    );
    act(() => {
      void result.current.submit(putDraft);
      void result.current.submit(patchParticipants);
    });
    await waitFor(() => expect(result.current.busy).toBe(false));
    expect(result.current.notice).toEqual({ kind: "stale" });
    expect(patches).toBe(0);
    expect(onStored).not.toHaveBeenCalled();
  });

  it("resends the same request on retry after a failure", async () => {
    const bodies: unknown[] = [];
    let fail = true;
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
        bodies.push(await request.json());
        if (fail) {
          fail = false;
          return problem("internal-error", 500);
        }
        return HttpResponse.json(plannerSession({ draftRevision: 2 }));
      }),
    );
    const { result, onStored } = renderWrites(parse(plannerSession()));
    act(() => void result.current.submit(putDraft));
    await waitFor(() => {
      expect(result.current.busy).toBe(false);
      expect(result.current.notice).toEqual({
        kind: "failed",
        unavailable: false,
      });
    });
    act(() => result.current.retry());
    await waitFor(() => {
      expect(onStored).toHaveBeenCalledTimes(1);
      expect(result.current.busy).toBe(false);
      expect(result.current.notice).toBeNull();
    });
    expect(bodies).toHaveLength(2);
    expect(bodies[1]).toEqual(bodies[0]);
  });

  it("resends a failed write once however often Try again is pressed", async () => {
    let puts = 0;
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async () => {
        puts += 1;
        if (puts === 1) return problem("internal-error", 500);
        await delay(30);
        return HttpResponse.json(plannerSession({ draftRevision: 2 }));
      }),
    );
    const { result } = renderWrites(parse(plannerSession()));
    act(() => void result.current.submit(putDraft));
    await waitFor(() => {
      expect(result.current.busy).toBe(false);
      expect(result.current.notice?.kind).toBe("failed");
    });
    act(() => {
      result.current.retry();
      result.current.retry();
    });
    await waitFor(() => expect(result.current.busy).toBe(false));
    expect(puts).toBe(2);
    expect(result.current.notice).toBeNull();
  });

  it("marks an unavailable release and a rejected change apart from a failure", async () => {
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("places-unavailable", 503),
      ),
    );
    const { result } = renderWrites(parse(plannerSession()));
    act(() => void result.current.submit(putDraft));
    await waitFor(() =>
      expect(result.current.notice).toEqual({
        kind: "failed",
        unavailable: true,
      }),
    );

    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("invalid-input", 422, { errors: [] }),
      ),
    );
    act(() => void result.current.submit(putDraft));
    await waitFor(() =>
      expect(result.current.notice).toEqual({ kind: "rejected" }),
    );
    // Focus goes back to the edited control rather than being lost.
    expect(result.current.focusRequest?.key).toBe(putDraft.focusKey);
  });

  it("reports a rejection or failure of an inline write only to its caller", async () => {
    server.use(
      http.patch(`${api}/planning-sessions/:id`, () =>
        problem("invalid-input", 422, {
          errors: [
            { pointer: "/startingPlaceId", code: "invalid", message: "No." },
          ],
        }),
      ),
    );
    const { result } = renderWrites(parse(plannerSession({ scope: "group" })));
    const inline = { ...patchParticipants, inline: true };
    let outcome: unknown;
    await act(async () => {
      outcome = await result.current.submit(inline);
    });
    expect(outcome).toEqual({
      kind: "rejected",
      errors: [
        { pointer: "/startingPlaceId", code: "invalid", message: "No." },
      ],
    });
    expect(result.current.notice).toBeNull();
    expect(result.current.focusRequest).toBeNull();
    expect(result.current.rejections).toBe(0);

    server.use(
      http.patch(`${api}/planning-sessions/:id`, () =>
        problem("internal-error", 500),
      ),
    );
    await act(async () => {
      outcome = await result.current.submit(inline);
    });
    expect(outcome).toEqual({ kind: "failed", unavailable: false });
    expect(result.current.notice).toBeNull();
    // Nothing is left for Try again.
    act(() => result.current.retry());
    expect(result.current.busy).toBe(false);
  });

  it("hands a closed session to the page", async () => {
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("planning-session-closed", 409, {
          state: "saved",
          scheduleId: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
        }),
      ),
    );
    const { result, onClosed, onSessionProblem } = renderWrites(
      parse(plannerSession()),
    );
    act(() => void result.current.submit(putDraft));
    await waitFor(() =>
      expect(onClosed).toHaveBeenCalledWith(
        "saved",
        "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
      ),
    );
    expect(onSessionProblem).not.toHaveBeenCalled();
  });

  it("hands a denial to the page without a notice", async () => {
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("access-denied", 403),
      ),
    );
    const { result, onSessionProblem } = renderWrites(parse(plannerSession()));
    act(() => void result.current.submit(putDraft));
    await waitFor(() =>
      expect(onSessionProblem).toHaveBeenCalledWith({ kind: "accessDenied" }),
    );
    expect(result.current.notice).toBeNull();
  });

  it("stays busy after a stored write until the page shows its response", async () => {
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        HttpResponse.json(plannerSession({ draftRevision: 2 })),
      ),
    );
    const { result, rerender, onStored } = renderWrites(
      parse(plannerSession()),
      { show: false },
    );
    await act(async () => {
      expect(await result.current.submit(putDraft)).toEqual({
        kind: "stored",
      });
    });
    // The write ended, but an edit now would start from the older session.
    expect(result.current.busy).toBe(true);
    expect(result.current.isBusy()).toBe(true);

    rerender({ shown: onStored.mock.lastCall![0] });
    expect(result.current.busy).toBe(false);
    expect(result.current.isBusy()).toBe(false);
  });

  it("stops waiting when the page shows another read, even an older one", async () => {
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        HttpResponse.json(plannerSession({ draftRevision: 2 })),
      ),
    );
    const { result, rerender } = renderWrites(parse(plannerSession()), {
      show: false,
    });
    await act(async () => {
      await result.current.submit(putDraft);
    });
    expect(result.current.busy).toBe(true);

    // A read in another language answered before the write was committed.
    rerender({ shown: parse(plannerSession()) });
    expect(result.current.busy).toBe(false);
    expect(result.current.isBusy()).toBe(false);
  });
});
