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

const place = (placeId: string, nameVi: string, nameEn: string | null) => ({
  placeId,
  nameVi,
  nameEn,
  indoorOutdoor: placeId === "p015" ? "outdoor" : "indoor",
  available: true,
});

export const linhId = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";
export const minhId = "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13";
export const cathedralStopId = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
export const lateStopId = "7c9e1a3b-5d7f-4b9c-8e2a-4f6b8d0e2a35";

/** A saved group schedule with a late stop, selections and two warnings. */
export function scheduleDetail(overrides: Record<string, unknown> = {}) {
  const summary = groupSchedule(1, "withinLimits");
  return {
    ...summary,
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
            stopId: cathedralStopId,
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
          {
            stopId: "8d0f2b4c-6e8a-4c0d-9f3b-5a7c9e1f3b46",
            place: place("p020", "Bến Nhà Rồng", null),
            startMinute: 660,
            endMinute: 720,
            selections: [],
          },
        ],
      },
      {
        date: "2026-12-13",
        stops: [
          {
            stopId: lateStopId,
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
        stopId: cathedralStopId,
      },
      {
        code: "somethingNew",
        message: "Một cảnh báo mới của máy chủ.",
        date: "2026-12-13",
        civilDate: null,
        stopId: null,
      },
    ],
    ...overrides,
  };
}

/** Serves one saved schedule for any identifier. */
/** The same itinerary, with the last stop back at the first stop's place. */
export function itineraryRevisitingCathedral() {
  const days = scheduleDetail().itinerary;
  const cathedral = days[0]!.stops[0]!.place;
  return days.map((day) => ({
    ...day,
    stops: day.stops.map((stop) =>
      stop.stopId === lateStopId ? { ...stop, place: cathedral } : stop,
    ),
  }));
}

export function serveSchedule(body: Record<string, unknown>) {
  server.use(http.get(`${api}/schedules/:id`, () => HttpResponse.json(body)));
}
