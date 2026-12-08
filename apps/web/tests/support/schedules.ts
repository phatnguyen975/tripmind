import { http, HttpResponse } from "msw";
import { api, saigonWeekend } from "./plans.ts";
import { server } from "./server.ts";

export interface ScheduleSummaryFixture {
  scheduleId: string;
  mode: "manual";
  scope: "individual" | "group";
  group: { groupId: string; name: string } | null;
  startDate: string;
  endDate: string;
  creatorDisplayName: string;
  savedAt: string;
  budgetStatus: {
    state: "withinLimits" | "overBudget";
    currentGroupBudgetVnd: number;
    exceededLimits: string[];
    participantsOverCap: string[];
  } | null;
}

export function scheduleSummary(
  index: number,
  overrides: Partial<ScheduleSummaryFixture> = {},
): ScheduleSummaryFixture {
  return {
    scheduleId: `9d2f4b6a-1c3e-4a5b-8d7f-${String(index).padStart(12, "0")}`,
    mode: "manual",
    scope: "individual",
    group: null,
    startDate: "2026-12-12",
    endDate: "2026-12-12",
    creatorDisplayName: "Linh",
    savedAt: "2026-12-07T03:10:00Z",
    budgetStatus: null,
    ...overrides,
  };
}

export function groupSchedule(
  index: number,
  state: "withinLimits" | "overBudget",
  overrides: Partial<ScheduleSummaryFixture> = {},
) {
  return scheduleSummary(index, {
    scope: "group",
    group: { groupId: saigonWeekend, name: "Saigon Weekend" },
    startDate: "2026-12-12",
    endDate: "2026-12-13",
    creatorDisplayName: "Minh",
    budgetStatus: {
      state,
      currentGroupBudgetVnd: 2500000,
      exceededLimits: state === "overBudget" ? ["groupBudget"] : [],
      participantsOverCap: [],
    },
    ...overrides,
  });
}

/** Serves the saved-schedule list as one page. */
export function serveSchedules(items: ScheduleSummaryFixture[]) {
  server.use(
    http.get(`${api}/schedules`, () =>
      HttpResponse.json({ items, nextCursor: null }),
    ),
  );
}

/**
 * Fails every place and release request the way an outage does, and counts
 * them, so a screen can prove it never asked.
 */
export function blockPlaceRequests() {
  const requests: string[] = [];
  const outage = ({ request }: { request: Request }) => {
    requests.push(new URL(request.url).pathname);
    return HttpResponse.json(
      {
        type: "urn:tripmind:problem:places-unavailable",
        title: "Unavailable",
        status: 503,
        detail: "Unavailable",
      },
      { status: 503 },
    );
  };
  server.use(
    http.all(`${api}/places*`, outage),
    http.all(`${api}/place-filter-options*`, outage),
    http.all(`${api}/releases*`, outage),
  );
  return requests;
}
