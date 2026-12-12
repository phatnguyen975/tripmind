import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";

// Group pages always read the trip participants, and an organizer's page also
// reads the invitation link status; tests that care about a card override
// these with `server.use`.
export const server = setupServer(
  // The Agent route follows an active run. This stream stays silent.
  http.get(
    "http://127.0.0.1:8080/planning-sessions/:id/agent-runs/:runId/events",
    () =>
      new HttpResponse(new ReadableStream(), {
        headers: { "Content-Type": "text/event-stream" },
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
