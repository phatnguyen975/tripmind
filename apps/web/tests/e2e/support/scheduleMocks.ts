import type { Page } from "@playwright/test";
import { saigonWeekend } from "./planMocks.js";

export interface ScheduleSummary {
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
  overrides: Partial<ScheduleSummary> = {},
): ScheduleSummary {
  return {
    scheduleId: `9d2f4b6a-1c3e-4a5b-8d7f-${String(index).padStart(12, "0")}`,
    mode: "manual",
    scope: "individual",
    group: null,
    startDate: "2026-12-12",
    endDate: "2026-12-13",
    creatorDisplayName: "Linh",
    savedAt: "2026-12-07T03:10:00Z",
    budgetStatus: null,
    ...overrides,
  };
}

export function groupSchedule(
  index: number,
  state: "withinLimits" | "overBudget",
  overrides: Partial<ScheduleSummary> = {},
) {
  return scheduleSummary(index, {
    scope: "group",
    group: { groupId: saigonWeekend, name: "Saigon Weekend" },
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

/** Serves the saved-schedule list, filtered by the `groupId` query. */
export async function mockSchedules(page: Page, items: ScheduleSummary[]) {
  await page.route("**/schedules?*", (route) => {
    const groupId = new URL(route.request().url()).searchParams.get("groupId");
    return route.fulfill({
      json: {
        items: items.filter(
          (item) => groupId === null || item.group?.groupId === groupId,
        ),
        nextCursor: null,
      },
    });
  });
}
