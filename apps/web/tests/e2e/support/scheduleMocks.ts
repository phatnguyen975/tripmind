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

const linhId = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";
const minhId = "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13";
export const stopId = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";

const place = (placeId: string, nameVi: string, nameEn: string | null) => ({
  placeId,
  nameVi,
  nameEn,
  indoorOutdoor: placeId === "p015" ? "outdoor" : "indoor",
  available: true,
});

/** The id of the schedule that `scheduleDetail` describes. */
export const detailId = scheduleSummary(1).scheduleId;

/** A saved group schedule with a stop after midnight, a selection and warnings. */
export function scheduleDetail() {
  return {
    ...groupSchedule(1, "withinLimits"),
    release: { version: "hcm-r1" },
    days: [
      { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
      { date: "2026-12-13", opensAtMinute: 1080, closesAtMinute: 1560 },
    ],
    startingPlace: place("p017", "Chợ Bến Thành", "Ben Thanh Market"),
    participants: [
      { participantId: linhId, displayName: "Linh", estimateVnd: 15000 },
      { participantId: minhId, displayName: "Minh", estimateVnd: 5000 },
    ],
    itinerary: [
      {
        date: "2026-12-12",
        stops: [
          {
            stopId,
            place: place(
              "p015",
              "Nhà thờ Đức Bà Sài Gòn",
              "Saigon Notre-Dame Cathedral Basilica",
            ),
            startMinute: 540,
            endMinute: 600,
            selections: [
              {
                participantId: linhId,
                options: [
                  {
                    optionId: "p015-m2",
                    name: "Gửi xe máy",
                    priceVnd: 5000,
                    visitChargeRelation: "addOn",
                    available: true,
                  },
                ],
              },
            ],
          },
        ],
      },
      {
        date: "2026-12-13",
        stops: [
          {
            stopId: "7c9e1a3b-5d7f-4b9c-8e2a-4f6b8d0e2a35",
            place: place("p017", "Chợ Bến Thành", "Ben Thanh Market"),
            startMinute: 1410,
            endMinute: 1470,
            selections: [],
          },
        ],
      },
    ],
    totalVnd: 20000,
    budgetAtAcceptanceVnd: 3000000,
    warnings: [
      {
        code: "holidayHoursUnverified",
        message: "Giờ mở cửa ngày lễ chưa được xác minh cho điểm dừng này.",
        date: "2026-12-12",
        civilDate: null,
        stopId,
      },
    ],
  };
}

/** Serves one saved schedule and records place and release requests. */
export async function mockSchedule(
  page: Page,
  body: object = scheduleDetail(),
) {
  const placeRequests: string[] = [];
  await page.route("**/schedules/*", (route) => {
    // The page itself is served by the dev server.
    if (route.request().resourceType() === "document") return route.fallback();
    return route.fulfill({ json: body });
  });
  // Only the API's place and release endpoints: the dev server also serves
  // source files whose paths contain "places".
  await page.route(
    (url) =>
      url.port === "8080" &&
      /^\/(places|place-filter-options|releases)(\/|$)/.test(url.pathname),
    (route) => {
      placeRequests.push(new URL(route.request().url()).pathname);
      return route.fulfill({ status: 503, json: {} });
    },
  );
  return placeRequests;
}

/** The same schedule, over both the group budget and the applicable cap. */
export function overBudgetDetail() {
  const detail = scheduleDetail();
  return {
    ...detail,
    budgetStatus: {
      state: "overBudget" as const,
      currentGroupBudgetVnd: 2500000,
      exceededLimits: ["groupBudget", "applicableCap"],
      participantsOverCap: [detail.participants[0]!.participantId],
    },
  };
}
