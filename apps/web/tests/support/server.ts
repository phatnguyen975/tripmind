import { delay, http, HttpResponse } from "msw";
import { setupServer } from "msw/node";

// Group pages always read the trip participants, and an organizer's page also
// reads the invitation link status; tests that care about a card override
// these with `server.use`.
export const server = setupServer(
  // Every page's footer reads the backend revision (FEAT-013). The read stays
  // unanswered, so it cannot reorder the responses of the page under test.
  http.get("http://127.0.0.1:8080/version", () => delay("infinite")),
  // The Agent route follows an active run. This stream stays silent.
  http.get(
    "http://127.0.0.1:8080/planning-sessions/:id/agent-runs/:runId/events",
    () =>
      new HttpResponse(new ReadableStream(), {
        headers: { "Content-Type": "text/event-stream" },
      }),
  ),
  // The saved schedule reads its stop reports (FEAT-011). It has none unless
  // a test overrides the read.
  http.get("http://127.0.0.1:8080/schedules/:id/stop-reports", () =>
    HttpResponse.json({ items: [], nextCursor: null }),
  ),
  // The Agent Mode panel reads the daily allowance (FEAT-008). Runs are left
  // unless a test overrides the read.
  http.get("http://127.0.0.1:8080/planning-sessions/:id/agent-allowance", () =>
    HttpResponse.json({
      scope: "individual",
      status: "available",
      dailyLimit: 5,
      used: 3,
      remaining: 2,
      accountingDate: "2026-12-20",
      resetAt: "2026-12-21T00:00:00+07:00",
    }),
  ),
  http.get("http://127.0.0.1:8080/groups/:id/invitation", () =>
    HttpResponse.json({ live: false, expiresAt: null }),
  ),
  http.get("http://127.0.0.1:8080/groups/:id/trip-participants", () =>
    HttpResponse.json({
      eligibleParticipants: [],
      unavailableMembers: [],
      limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
    }),
  ),
);
