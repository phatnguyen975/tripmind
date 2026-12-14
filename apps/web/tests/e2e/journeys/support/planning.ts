import { readFileSync } from "node:fs";
import { getJourneyEnv, getOpenMeteoState } from "./journeyHarness.js";

/** A calendar date in Vietnam's time zone, the date Itinerary Planning uses. */
function vietnamToday(): Date {
  const parts = new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Ho_Chi_Minh",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).formatToParts(new Date());
  const get = (type: string) =>
    Number(parts.find((p) => p.type === type)?.value);
  return new Date(Date.UTC(get("year"), get("month") - 1, get("day")));
}

/**
 * Returns the trip date that many days after today in Vietnam. Journeys run on
 * the real clock, so dates derive from the run date and stay inside the
 * seven-day forecast horizon for offsets 0 to 6.
 */
export function tripDate(daysFromToday: number): string {
  const date = vietnamToday();
  date.setUTCDate(date.getUTCDate() + daysFromToday);
  return date.toISOString().slice(0, 10);
}

/** The start request of an individual session of two consecutive days. */
export function individualStartBody(
  firstDate: string,
  budgetVnd = 1_000_000,
): Record<string, unknown> {
  const day = (offset: number) => {
    const date = new Date(`${firstDate}T00:00:00Z`);
    date.setUTCDate(date.getUTCDate() + offset);
    return {
      date: date.toISOString().slice(0, 10),
      opensAtMinute: 480,
      closesAtMinute: 1260,
    };
  };
  return {
    scope: "individual",
    days: [day(0), day(1)],
    startingPlaceId: "p017",
    individualBudgetVnd: budgetVnd,
  };
}

/** A draft stop at an hcm-r1 place, with times as minutes after midnight. */
export function stop(placeId: string, startMinute: number, endMinute: number) {
  return { placeId, startMinute, endMinute };
}

/** Outdoor hcm-r1 places, one in each 0.1° forecast cell other than the main one. */
export const OUTDOOR_PLACES_BY_CELL: ReadonlyArray<{
  placeId: string;
  cell: string;
}> = [
  { placeId: "p023", cell: "11.1,106.5" },
  { placeId: "p055", cell: "10.4,107.0" },
  { placeId: "p035", cell: "10.9,106.8" },
  { placeId: "p050", cell: "10.8,106.8" },
  { placeId: "p047", cell: "10.8,106.6" },
  { placeId: "p024", cell: "10.7,106.7" },
];

/**
 * Picks an outdoor place whose forecast cell the backend has not cached, so a
 * simulated outage reaches the provider whatever earlier journeys fetched in
 * the same run.
 */
export async function outdoorPlaceInUncachedCell(): Promise<{
  placeId: string;
  cell: string;
}> {
  const { cachedCells } = await getOpenMeteoState();
  const pick = OUTDOOR_PLACES_BY_CELL.find(
    (p) => !cachedCells.includes(p.cell),
  );
  if (!pick) {
    throw new Error(
      "Every outdoor forecast cell is cached; use a fresh harness instance for the outage scenario.",
    );
  }
  return pick;
}

export interface ApiResponse<T = unknown> {
  status: number;
  headers: Headers;
  body: T;
}

/** Sends a planning request over HTTP with a member's access token, or none. */
export async function planningApi<T = unknown>(
  token: string | null,
  method: string,
  path: string,
  body?: unknown,
  headers: Record<string, string> = {},
): Promise<ApiResponse<T>> {
  const { apiUrl } = getJourneyEnv();
  const res = await fetch(`${apiUrl}${path}`, {
    method,
    headers: {
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(body === undefined ? {} : { "Content-Type": "application/json" }),
      ...headers,
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const text = await res.text();
  const isJson = res.headers.get("Content-Type")?.includes("json") ?? false;
  return {
    status: res.status,
    headers: res.headers,
    body: (text && isJson ? JSON.parse(text) : text || null) as T,
  };
}

/** The first published public holiday beyond the forecast horizon. */
export function nextHoliday(): string {
  const after = tripDate(7);
  const dates = [2026, 2027].flatMap((year) => {
    const file = new URL(
      `../../../../../../data/vn-public-holidays/${year}/holidays-VN-${year}-r1.json`,
      import.meta.url,
    );
    const calendar = JSON.parse(readFileSync(file, "utf8")) as {
      holidays: Array<{ date: string }>;
    };
    return calendar.holidays.map((holiday) => holiday.date);
  });
  const next = dates.sort().find((day) => day > after);
  if (!next) throw new Error(`no published holiday after ${after}`);
  return next;
}
