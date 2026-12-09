import { parseVndAmount } from "@/shared/i18n";
import type { ComboboxOption } from "@/shared/ui";
import type { TripInputs } from "../api/planningSchemas";
import type {
  ChangeInputsRequest,
  StartPlanningRequest,
  TripDay,
} from "../api/plansApi";

export const MAX_TRIP_DAYS = 7;
const MAX_DAYS_AHEAD = 365;
const MINUTES_PER_DAY = 1440;

export interface HoursRow {
  /** `HH:MM` in Ho Chi Minh City time. */
  opensAt: string;
  closesAt: string;
  /** The closing time falls on the next date. */
  nextDay: boolean;
}

export interface TripFormValues {
  scope: "individual" | "group";
  groupId: string | null;
  startDate: string;
  dayCount: string;
  sameHours: boolean;
  /** Row 0 holds the shared hours; otherwise one row per trip date. */
  hours: HoursRow[];
  startingPlace: ComboboxOption | null;
  budget: string;
}

export type TripField =
  | "group"
  | "start-date"
  | "day-count"
  | `opens-${number}`
  | `closes-${number}`
  | "starting-place"
  | "budget";

export type TripErrorKey =
  | "e.required"
  | "e.daysCount"
  | "e.window"
  | "e.overlap"
  | "e.firstDate"
  | "e.startingPlace"
  | "e.placeNotInRelease"
  | "e.budget"
  | "e.group"
  | "e.invalid";

export interface TripError {
  field: TripField;
  message: TripErrorKey;
}

export const defaultHours: HoursRow = {
  opensAt: "08:00",
  closesAt: "21:00",
  nextDay: false,
};

export function defaultTripForm(): TripFormValues {
  return {
    scope: "individual",
    groupId: null,
    startDate: "",
    dayCount: "1",
    sameHours: true,
    hours: Array.from({ length: MAX_TRIP_DAYS }, () => ({ ...defaultHours })),
    startingPlace: null,
    budget: "",
  };
}

/** Today's calendar date in Ho Chi Minh City, whatever the browser's zone. */
export function hcmToday(now: Date): string {
  // The en-CA locale formats dates as YYYY-MM-DD.
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Ho_Chi_Minh",
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(now);
}

/** The calendar date `days` after `date`, both as YYYY-MM-DD. */
export function addDays(date: string, days: number): string {
  const value = new Date(`${date}T00:00:00Z`);
  value.setUTCDate(value.getUTCDate() + days);
  return value.toISOString().slice(0, 10);
}

/** The number of trip days entered, or null outside 1–7. */
export function parseDayCount(text: string): number | null {
  if (!/^\d+$/.test(text.trim())) return null;
  const count = Number(text);
  return count >= 1 && count <= MAX_TRIP_DAYS ? count : null;
}

function minutes(time: string): number | null {
  const match = /^(\d{2}):(\d{2})$/.exec(time);
  if (!match) return null;
  const value = Number(match[1]) * 60 + Number(match[2]);
  return value < MINUTES_PER_DAY ? value : null;
}

const isDate = (text: string) =>
  /^\d{4}-\d{2}-\d{2}$/.test(text) &&
  !Number.isNaN(new Date(`${text}T00:00:00Z`).getTime()) &&
  new Date(`${text}T00:00:00Z`).toISOString().startsWith(text);

interface CheckedTrip {
  days: TripDay[];
  startingPlaceId: string;
  /** The individual budget, or null for a group trip. */
  budget: number | null;
}

/**
 * Checks the dates, hours, starting point and budget. The today and 365-day
 * bounds apply only when `checkFirstDate` is set.
 */
function checkTripFields(
  values: TripFormValues,
  now: Date,
  checkFirstDate: boolean,
): { errors: TripError[]; trip?: CheckedTrip } {
  const errors: TripError[] = [];
  const today = hcmToday(now);
  const dateValid =
    isDate(values.startDate) &&
    (!checkFirstDate ||
      (values.startDate >= today &&
        values.startDate <= addDays(today, MAX_DAYS_AHEAD)));
  if (!dateValid) errors.push({ field: "start-date", message: "e.firstDate" });

  const count = parseDayCount(values.dayCount);
  if (count === null)
    errors.push({ field: "day-count", message: "e.daysCount" });

  const rows = values.sameHours ? 1 : (count ?? 1);
  const windows: { opens: number; closes: number }[] = [];
  for (let index = 0; index < rows; index++) {
    const row = values.hours[index] ?? defaultHours;
    const opens = minutes(row.opensAt);
    const closesAt = minutes(row.closesAt);
    if (opens === null) {
      errors.push({ field: `opens-${index}`, message: "e.required" });
    }
    if (closesAt === null) {
      errors.push({ field: `closes-${index}`, message: "e.required" });
    }
    if (opens === null || closesAt === null) continue;
    const closes = closesAt + (row.nextDay ? MINUTES_PER_DAY : 0);
    if (closes <= opens || closes - opens > MINUTES_PER_DAY) {
      errors.push({ field: `closes-${index}`, message: "e.window" });
      continue;
    }
    windows[index] = { opens, closes };
  }
  if (!values.sameHours) {
    for (let index = 0; index + 1 < rows; index++) {
      const current = windows[index];
      const next = windows[index + 1];
      if (current && next && current.closes > MINUTES_PER_DAY + next.opens) {
        errors.push({ field: `closes-${index}`, message: "e.overlap" });
      }
    }
  }

  if (!values.startingPlace) {
    errors.push({ field: "starting-place", message: "e.startingPlace" });
  }
  const budget =
    values.scope === "individual" ? parseVndAmount(values.budget) : null;
  if (values.scope === "individual" && budget === null) {
    errors.push({ field: "budget", message: "e.budget" });
  }

  if (errors.length > 0 || count === null || !values.startingPlace) {
    return { errors };
  }
  const days: TripDay[] = Array.from({ length: count }, (_, index) => {
    const window = windows[values.sameHours ? 0 : index]!;
    return {
      date: addDays(values.startDate, index),
      opensAtMinute: window.opens,
      closesAtMinute: window.closes,
    };
  });
  return {
    errors,
    trip: { days, startingPlaceId: values.startingPlace.id, budget },
  };
}

/**
 * Checks the entries against the start contract's bounds and builds the
 * request. Errors are listed in the order the fields appear.
 */
export function validateTrip(
  values: TripFormValues,
  now: Date,
): { errors: TripError[]; request?: StartPlanningRequest } {
  const groupErrors: TripError[] =
    values.scope === "group" && !values.groupId
      ? [{ field: "group", message: "e.group" }]
      : [];
  const { errors, trip } = checkTripFields(values, now, true);
  if (groupErrors.length > 0 || !trip) {
    return { errors: sortByField([...groupErrors, ...errors]) };
  }
  const { days, startingPlaceId, budget } = trip;
  return {
    errors,
    request:
      values.scope === "group"
        ? { scope: "group", groupId: values.groupId!, days, startingPlaceId }
        : {
            scope: "individual",
            days,
            startingPlaceId,
            individualBudgetVnd: budget!,
          },
  };
}

export type TripChanges = Omit<ChangeInputsRequest, "inputRevision">;

const sameDays = (a: TripDay[], b: TripDay[]) =>
  a.length === b.length &&
  a.every(
    (day, index) =>
      day.date === b[index]!.date &&
      day.opensAtMinute === b[index]!.opensAtMinute &&
      day.closesAtMinute === b[index]!.closesAtMinute,
  );

/**
 * Checks edited trip details and lists only the inputs that changed. As in
 * the input change contract, the today and 365-day bounds apply only when
 * the first date changes, and a group trip never sends a budget.
 */
export function validateTripChange(
  values: TripFormValues,
  inputs: TripInputs,
  now: Date,
): { errors: TripError[]; changes?: TripChanges } {
  const firstDate = inputs.days[0]!.date;
  const { errors, trip } = checkTripFields(
    values,
    now,
    values.startDate !== firstDate,
  );
  if (!trip) return { errors: sortByField(errors) };
  const changes: TripChanges = {};
  if (!sameDays(trip.days, inputs.days)) changes.days = trip.days;
  if (trip.startingPlaceId !== inputs.startingPlace.placeId) {
    changes.startingPlaceId = trip.startingPlaceId;
  }
  if (
    inputs.scope === "individual" &&
    trip.budget !== null &&
    trip.budget !== inputs.individualBudgetVnd
  ) {
    changes.individualBudgetVnd = trip.budget;
  }
  return { errors, changes };
}

const clock = (minute: number) => {
  const inDay = minute % MINUTES_PER_DAY;
  return `${String(Math.floor(inDay / 60)).padStart(2, "0")}:${String(inDay % 60).padStart(2, "0")}`;
};

/** The trip details form filled from a session's stored inputs. */
export function tripFormFromSession(
  inputs: TripInputs,
  startingPlaceLabel: string,
): TripFormValues {
  const rows: HoursRow[] = inputs.days.map((day) => ({
    opensAt: clock(day.opensAtMinute),
    closesAt: clock(day.closesAtMinute),
    // Midnight closes the day as 00:00 on the next date.
    nextDay: day.closesAtMinute >= MINUTES_PER_DAY,
  }));
  const first = inputs.days[0]!;
  return {
    scope: inputs.scope,
    groupId: inputs.group?.groupId ?? null,
    startDate: first.date,
    dayCount: String(inputs.days.length),
    sameHours: inputs.days.every(
      (day) =>
        day.opensAtMinute === first.opensAtMinute &&
        day.closesAtMinute === first.closesAtMinute,
    ),
    hours: Array.from(
      { length: MAX_TRIP_DAYS },
      (_, index) => rows[index] ?? { ...rows[0]! },
    ),
    startingPlace: {
      id: inputs.startingPlace.placeId,
      label: startingPlaceLabel,
    },
    budget:
      inputs.individualBudgetVnd === null
        ? ""
        : String(inputs.individualBudgetVnd),
  };
}

function fieldRank(field: TripField): number {
  if (field === "group") return 0;
  if (field === "start-date") return 1;
  if (field === "day-count") return 2;
  const hours = /^(opens|closes)-(\d+)$/.exec(field);
  if (hours) return 10 + Number(hours[2]) * 2 + (hours[1] === "closes" ? 1 : 0);
  return field === "starting-place" ? 100 : 101;
}

function sortByField(errors: TripError[]): TripError[] {
  return [...errors].sort((a, b) => fieldRank(a.field) - fieldRank(b.field));
}

/** The form field that a `422` pointer names, or null for no field. */
export function fieldForPointer(
  pointer: string,
  sameHours: boolean,
): TripField | null {
  if (pointer === "/days") return "day-count";
  if (/^\/days\/\d+\/date$/.test(pointer)) return "start-date";
  const hours = /^\/days\/(\d+)\/(opensAtMinute|closesAtMinute)$/.exec(pointer);
  if (hours) {
    const index = sameHours ? 0 : Number(hours[1]);
    return hours[2] === "opensAtMinute" ? `opens-${index}` : `closes-${index}`;
  }
  if (pointer === "/startingPlaceId") return "starting-place";
  if (pointer === "/individualBudgetVnd") return "budget";
  if (pointer === "/groupId") return "group";
  return null;
}

/** The message shown below a field that the server rejected. */
export function serverErrorKey(field: TripField): TripErrorKey {
  if (field === "start-date") return "e.firstDate";
  if (field === "day-count") return "e.daysCount";
  if (field.startsWith("opens-") || field.startsWith("closes-")) {
    return "e.window";
  }
  if (field === "starting-place") return "e.placeNotInRelease";
  if (field === "budget") return "e.budget";
  return "e.group";
}
