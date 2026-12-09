import { afterAll, beforeAll, describe, expect, it, vi } from "vitest";
import { plannerSession } from "../../../../tests/support/plans";
import { planningSessionSchema } from "../api/planningSchemas";
import {
  addDays,
  defaultTripForm,
  fieldForPointer,
  hcmToday,
  tripFormFromSession,
  validateTrip,
  validateTripChange,
  type TripFormValues,
} from "./tripForm";

// The browser's time zone must never decide "today": run these checks under
// a zone far from Ho Chi Minh City (UTC+7).
beforeAll(() => vi.stubEnv("TZ", "America/Los_Angeles"));
afterAll(() => vi.unstubAllEnvs());

// 2026-12-07 10:00 in Ho Chi Minh City.
const now = new Date("2026-12-07T03:00:00Z");

function individual(overrides: Partial<TripFormValues> = {}): TripFormValues {
  return {
    ...defaultTripForm(),
    startDate: "2026-12-12",
    dayCount: "2",
    startingPlace: { id: "p017", label: "Chợ Bến Thành" },
    budget: "1.000.000",
    ...overrides,
  };
}

const row = (opensAt: string, closesAt: string, nextDay = false) => ({
  opensAt,
  closesAt,
  nextDay,
});

const fields = (values: TripFormValues, at = now) =>
  validateTrip(values, at).errors.map((error) => [error.field, error.message]);

describe("hcmToday", () => {
  it("uses the Ho Chi Minh City calendar date whatever the browser zone", () => {
    expect(new Date().getTimezoneOffset()).not.toBe(-420);
    // 2026-12-08 00:30 in Ho Chi Minh City is still 7 December in UTC.
    expect(hcmToday(new Date("2026-12-07T17:30:00Z"))).toBe("2026-12-08");
    expect(hcmToday(new Date("2026-12-07T16:59:00Z"))).toBe("2026-12-07");
  });

  it("adds calendar days across months and years", () => {
    expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
    expect(addDays("2026-12-08", 365)).toBe("2027-12-08");
  });
});

describe("validateTrip", () => {
  it("builds an individual start with consecutive dates and minute windows", () => {
    const result = validateTrip(individual(), now);
    expect(result.errors).toEqual([]);
    expect(result.request).toEqual({
      scope: "individual",
      days: [
        { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
        { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
      ],
      startingPlaceId: "p017",
      individualBudgetVnd: 1000000,
    });
  });

  it("builds a group start with its group and no budget", () => {
    const result = validateTrip(
      individual({ scope: "group", groupId: "g-1", budget: "" }),
      now,
    );
    expect(result.errors).toEqual([]);
    expect(result.request).toEqual({
      scope: "group",
      groupId: "g-1",
      days: [
        { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
        { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
      ],
      startingPlaceId: "p017",
    });
  });

  it.each([
    [
      "a past first date",
      { startDate: "2026-12-06" },
      "start-date",
      "e.firstDate",
    ],
    ["8 days", { dayCount: "8" }, "day-count", "e.daysCount"],
    ["0 days", { dayCount: "0" }, "day-count", "e.daysCount"],
    [
      "more than 365 days ahead",
      { startDate: "2027-12-08" },
      "start-date",
      "e.firstDate",
    ],
    ["no start date", { startDate: "" }, "start-date", "e.firstDate"],
    [
      "a same-date window that closes before it opens",
      { hours: [row("21:00", "08:00")] },
      "closes-0",
      "e.window",
    ],
    [
      "a window longer than 24 hours",
      { hours: [row("08:00", "08:01", true)] },
      "closes-0",
      "e.window",
    ],
    ["a budget of 999 VND", { budget: "999" }, "budget", "e.budget"],
    [
      "a budget above 1,000,000,000 VND",
      { budget: "1000000001" },
      "budget",
      "e.budget",
    ],
    [
      "no starting point",
      { startingPlace: null },
      "starting-place",
      "e.startingPlace",
    ],
  ] as const)(
    "rejects %s below its field",
    (_name, overrides, field, message) => {
      expect(fields(individual(overrides as Partial<TripFormValues>))).toEqual([
        [field, message],
      ]);
    },
  );

  it("rejects a window that overlaps the next date's window", () => {
    expect(
      fields(
        individual({
          sameHours: false,
          hours: [row("18:00", "03:00", true), row("02:00", "21:00")],
        }),
      ),
    ).toEqual([["closes-0", "e.overlap"]]);
  });

  it("asks for a group on a group trip", () => {
    expect(fields(individual({ scope: "group", groupId: null }))).toEqual([
      ["group", "e.group"],
    ]);
  });

  it("lists every error in field order", () => {
    expect(
      fields(
        individual({
          startDate: "2026-12-06",
          startingPlace: null,
          budget: "999",
        }),
      ),
    ).toEqual([
      ["start-date", "e.firstDate"],
      ["starting-place", "e.startingPlace"],
      ["budget", "e.budget"],
    ]);
  });

  it.each([
    ["today", { startDate: "2026-12-07", dayCount: "1" }],
    ["7 days", { startDate: "2026-12-12", dayCount: "7" }],
    ["365 days ahead", { startDate: "2027-12-07", dayCount: "1" }],
    ["1,000 VND", { budget: "1000" }],
    ["1,000,000,000 VND", { budget: "1.000.000.000" }],
  ] as const)("accepts %s", (_name, overrides) => {
    expect(
      validateTrip(individual(overrides as Partial<TripFormValues>), now)
        .errors,
    ).toEqual([]);
  });

  it("sends 18:00 to 02:00 the next day as minutes 1080 to 1560", () => {
    const result = validateTrip(
      individual({ dayCount: "1", hours: [row("18:00", "02:00", true)] }),
      now,
    );
    expect(result.request?.days).toEqual([
      { date: "2026-12-12", opensAtMinute: 1080, closesAtMinute: 1560 },
    ]);
  });

  it("uses each date's own hours when the hours differ by date", () => {
    const result = validateTrip(
      individual({
        sameHours: false,
        hours: [row("08:00", "12:00"), row("18:00", "02:00", true)],
      }),
      now,
    );
    expect(result.request?.days).toEqual([
      { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 720 },
      { date: "2026-12-13", opensAtMinute: 1080, closesAtMinute: 1560 },
    ]);
  });

  it("counts today in Ho Chi Minh City just after local midnight", () => {
    // 2026-12-08 00:30 in Ho Chi Minh City.
    const lateNight = new Date("2026-12-07T17:30:00Z");
    expect(
      validateTrip(
        individual({ startDate: "2026-12-08", dayCount: "2" }),
        lateNight,
      ).request?.days.map((day) => day.date),
    ).toEqual(["2026-12-08", "2026-12-09"]);
    expect(fields(individual({ startDate: "2026-12-07" }), lateNight)).toEqual([
      ["start-date", "e.firstDate"],
    ]);
  });
});

describe("fieldForPointer", () => {
  it.each([
    ["/days/0/date", true, "start-date"],
    ["/days/3/date", true, "start-date"],
    ["/days", true, "day-count"],
    ["/days/1/opensAtMinute", false, "opens-1"],
    ["/days/1/closesAtMinute", false, "closes-1"],
    ["/days/1/closesAtMinute", true, "closes-0"],
    ["/startingPlaceId", true, "starting-place"],
    ["/individualBudgetVnd", true, "budget"],
    ["/groupId", true, "group"],
    ["/scope", true, null],
  ] as const)("maps %s", (pointer, sameHours, field) => {
    expect(fieldForPointer(pointer, sameHours)).toBe(field);
  });
});

const inputsOf = (fixture: Parameters<typeof plannerSession>[0] = {}) =>
  planningSessionSchema.parse(plannerSession(fixture)).inputs;

describe("trip details from a session", () => {
  it("fills the form from the stored inputs", () => {
    const values = tripFormFromSession(inputsOf(), "Phố đi bộ Nguyễn Huệ");
    expect(values).toMatchObject({
      scope: "individual",
      startDate: "2026-12-12",
      dayCount: "2",
      sameHours: true,
      startingPlace: { id: "p017", label: "Phố đi bộ Nguyễn Huệ" },
      budget: "1000000",
    });
    expect(values.hours).toHaveLength(7);
    expect(values.hours[0]).toEqual(row("08:00", "21:00"));
  });

  it("shows windows that end the next day, including at midnight, per date", () => {
    const values = tripFormFromSession(
      inputsOf({
        days: [
          { date: "2026-12-12", opensAtMinute: 1080, closesAtMinute: 1560 },
          { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1440 },
        ],
      }),
      "Phố đi bộ Nguyễn Huệ",
    );
    expect(values.sameHours).toBe(false);
    expect(values.hours.slice(0, 2)).toEqual([
      row("18:00", "02:00", true),
      row("08:00", "00:00", true),
    ]);
    // Unchanged entries round-trip without a change.
    expect(
      validateTripChange(
        values,
        inputsOf({
          days: [
            { date: "2026-12-12", opensAtMinute: 1080, closesAtMinute: 1560 },
            { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1440 },
          ],
        }),
        now,
      ),
    ).toEqual({ errors: [], changes: {} });
  });
});

describe("validateTripChange", () => {
  it("sends only the changed dates when a trip is shortened", () => {
    const inputs = inputsOf();
    const values = { ...tripFormFromSession(inputs, "x"), dayCount: "1" };
    expect(validateTripChange(values, inputs, now)).toEqual({
      errors: [],
      changes: {
        days: [
          { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
        ],
      },
    });
  });

  it("keeps a passed first date when only a window changes", () => {
    // The trip started on 2026-12-12; it is now 2026-12-14.
    const later = new Date("2026-12-14T03:00:00Z");
    const inputs = inputsOf();
    const values = {
      ...tripFormFromSession(inputs, "x"),
      sameHours: false,
      hours: [
        row("09:00", "20:00"),
        row("08:00", "21:00"),
        ...Array.from({ length: 5 }, () => row("08:00", "21:00")),
      ],
    };
    expect(validateTripChange(values, inputs, later)).toEqual({
      errors: [],
      changes: {
        days: [
          { date: "2026-12-12", opensAtMinute: 540, closesAtMinute: 1200 },
          { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
        ],
      },
    });
  });

  it("applies the first-date bounds when the first date changes", () => {
    const inputs = inputsOf();
    const values = {
      ...tripFormFromSession(inputs, "x"),
      startDate: "2026-12-06",
    };
    expect(validateTripChange(values, inputs, now).errors).toEqual([
      { field: "start-date", message: "e.firstDate" },
    ]);
  });

  it("still checks windows and overlaps when the first date is kept", () => {
    const inputs = inputsOf();
    const values = {
      ...tripFormFromSession(inputs, "x"),
      hours: [
        row("21:00", "08:00"),
        ...Array.from({ length: 6 }, () => row("08:00", "21:00")),
      ],
    };
    expect(validateTripChange(values, inputs, now).errors).toEqual([
      { field: "closes-0", message: "e.window" },
    ]);
  });

  it("sends a changed starting point and budget, and nothing when nothing changed", () => {
    const inputs = inputsOf();
    const values = tripFormFromSession(inputs, "x");
    expect(validateTripChange(values, inputs, now)).toEqual({
      errors: [],
      changes: {},
    });
    expect(
      validateTripChange(
        {
          ...values,
          startingPlace: { id: "p015", label: "Nhà thờ Đức Bà" },
          budget: "1.500.000",
        },
        inputs,
        now,
      ).changes,
    ).toEqual({ startingPlaceId: "p015", individualBudgetVnd: 1500000 });
  });

  it("never sends a budget for a group trip", () => {
    const inputs = inputsOf({ scope: "group" });
    const values = { ...tripFormFromSession(inputs, "x"), budget: "5000" };
    expect(values.scope).toBe("group");
    expect(validateTripChange(values, inputs, now)).toEqual({
      errors: [],
      changes: {},
    });
  });
});
