import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";

// Group pages always read the trip participants; tests that care about the
// card override this with `server.use`.
export const server = setupServer(
  http.get("http://127.0.0.1:8080/groups/:id/trip-participants", () =>
    HttpResponse.json({
      eligibleParticipants: [],
      unavailableMembers: [],
      limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
    }),
  ),
);
