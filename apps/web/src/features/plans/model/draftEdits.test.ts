import { describe, expect, it } from "vitest";
import {
  linh,
  minh,
  plannerSession,
  type StopFixture,
} from "../../../../tests/support/plans";
import { planningSessionSchema } from "../api/planningSchemas";
import {
  addStop,
  MAX_STOPS_PER_DATE,
  moveStopToDate,
  moveStopWithinDate,
  removeStop,
  reorderStop,
  replaceStopPlace,
  setOption,
  setStopTimes,
  toDraftRequest,
  toEditableItinerary,
  type EditableDay,
} from "./draftEdits";

const s1 = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
const s2 = "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46";
const dec12 = { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 };

function itineraryOf(stops: Record<string, StopFixture[]>, days = [dec12]) {
  const session = planningSessionSchema.parse(
    plannerSession({ scope: "group", days, itinerary: stops }),
  );
  return toEditableItinerary(session.draft);
}

function expectOk(result: ReturnType<typeof addStop>): EditableDay[] {
  if (!result.ok) throw new Error(`refused: ${result.reason}`);
  return result.itinerary;
}

const twelveStops = (): StopFixture[] =>
  Array.from({ length: MAX_STOPS_PER_DATE }, (_, index) => ({
    stopId: `6b8d0f2a-4c6e-4a8b-9d1f-${String(index).padStart(12, "0")}`,
    placeId: "p017",
    startMinute: 480 + index * 30,
    endMinute: 500 + index * 30,
  }));

describe("draft edits", () => {
  it("keeps every stop, its identity and its selections in the stored draft", () => {
    // The trip became 2026-12-12 only; the stop on 2026-12-13 stays.
    const itinerary = itineraryOf({
      "2026-12-12": [
        {
          stopId: s1,
          placeId: "p002",
          startMinute: 540,
          endMinute: 630,
          selections: { [minh]: ["p002-m2"] },
        },
      ],
      "2026-12-13": [
        { stopId: s2, placeId: "p001", startMinute: 600, endMinute: 690 },
      ],
    });
    const withNew = expectOk(
      addStop(itinerary, dec12, { placeId: "p015", durationMin: 30 }),
    );

    expect(toDraftRequest(4, withNew)).toEqual({
      draftRevision: 4,
      itinerary: [
        {
          date: "2026-12-12",
          stops: [
            {
              stopId: s1,
              placeId: "p002",
              startMinute: 540,
              endMinute: 630,
              selections: [{ participantId: minh, optionIds: ["p002-m2"] }],
            },
            {
              placeId: "p015",
              startMinute: 630,
              endMinute: 660,
              selections: [],
            },
          ],
        },
        {
          date: "2026-12-13",
          stops: [
            {
              stopId: s2,
              placeId: "p001",
              startMinute: 600,
              endMinute: 690,
              selections: [],
            },
          ],
        },
      ],
    });
  });

  it("starts a new stop at the opening of an empty date", () => {
    const itinerary = expectOk(
      addStop([], dec12, { placeId: "p001", durationMin: 90 }),
    );
    expect(itinerary).toEqual([
      {
        date: "2026-12-12",
        stops: [
          { placeId: "p001", startMinute: 480, endMinute: 570, selections: [] },
        ],
      },
    ]);
  });

  it("reorders, replaces and removes stops as a creator edits a date", () => {
    // AC-014: p001 then p002; reorder, replace p001 with p015, remove p002.
    let itinerary = itineraryOf({
      "2026-12-12": [
        {
          stopId: s1,
          placeId: "p001",
          startMinute: 540,
          endMinute: 630,
          selections: { [linh]: ["p001-d1"] },
        },
        { stopId: s2, placeId: "p002", startMinute: 660, endMinute: 750 },
      ],
    });
    itinerary = moveStopWithinDate(
      itinerary,
      { date: "2026-12-12", index: 1 },
      -1,
    );
    expect(itinerary[0].stops.map((stop) => stop.stopId)).toEqual([s2, s1]);
    expect(itinerary[0].stops[0].startMinute).toBe(660);

    itinerary = replaceStopPlace(
      itinerary,
      { date: "2026-12-12", index: 1 },
      "p015",
    );
    itinerary = removeStop(itinerary, { date: "2026-12-12", index: 0 });

    expect(toDraftRequest(5, itinerary).itinerary).toEqual([
      {
        date: "2026-12-12",
        stops: [
          {
            stopId: s1,
            placeId: "p015",
            startMinute: 540,
            endMinute: 630,
            selections: [],
          },
        ],
      },
    ]);
  });

  it("refuses a 13th stop on a date before any request", () => {
    const itinerary = itineraryOf({ "2026-12-12": twelveStops() });
    expect(
      addStop(itinerary, dec12, { placeId: "p001", durationMin: 60 }),
    ).toEqual({ ok: false, reason: "dateFull" });
  });

  it("appends a stop moved to another date with its identity and times", () => {
    const itinerary = itineraryOf(
      {
        "2026-12-12": [
          { stopId: s1, placeId: "p001", startMinute: 540, endMinute: 630 },
        ],
        "2026-12-13": [
          { stopId: s2, placeId: "p002", startMinute: 480, endMinute: 570 },
        ],
      },
      [dec12, { ...dec12, date: "2026-12-13" }],
    );
    const moved = expectOk(
      moveStopToDate(itinerary, { date: "2026-12-12", index: 0 }, "2026-12-13"),
    );
    expect(toDraftRequest(2, moved).itinerary).toEqual([
      {
        date: "2026-12-13",
        stops: [
          expect.objectContaining({ stopId: s2 }),
          expect.objectContaining({
            stopId: s1,
            startMinute: 540,
            endMinute: 630,
          }),
        ],
      },
    ]);
  });

  it("never moves a stop to the date it is already on", () => {
    const itinerary = itineraryOf({
      "2026-12-12": [
        { stopId: s1, placeId: "p001", startMinute: 540, endMinute: 630 },
      ],
    });
    expect(() =>
      moveStopToDate(itinerary, { date: "2026-12-12", index: 0 }, "2026-12-12"),
    ).toThrow(RangeError);
  });

  it("refuses to move a stop to a date that already has 12 stops", () => {
    const itinerary = itineraryOf({
      "2026-12-12": twelveStops(),
      "2026-12-13": [
        { stopId: s2, placeId: "p002", startMinute: 480, endMinute: 570 },
      ],
    });
    expect(
      moveStopToDate(itinerary, { date: "2026-12-13", index: 0 }, "2026-12-12"),
    ).toEqual({ ok: false, reason: "dateFull" });
  });

  it("changes a stop's start and duration within the contract's minute bounds", () => {
    const itinerary = itineraryOf({
      "2026-12-12": [
        { stopId: s1, placeId: "p001", startMinute: 540, endMinute: 630 },
      ],
    });
    const position = { date: "2026-12-12", index: 0 };
    const changed = expectOk(setStopTimes(itinerary, position, 570, 90));
    expect(changed[0].stops[0]).toMatchObject({
      startMinute: 570,
      endMinute: 660,
    });
    expect(setStopTimes(itinerary, position, 2879, 1)).toMatchObject({
      ok: true,
    });
    expect(setStopTimes(itinerary, position, 2800, 90)).toEqual({
      ok: false,
      reason: "timeOutOfRange",
    });
    expect(setStopTimes(itinerary, position, 570, 0)).toEqual({
      ok: false,
      reason: "timeOutOfRange",
    });
  });

  it("refuses a new stop that would end after the contract's last minute", () => {
    const late = {
      date: "2026-12-12",
      opensAtMinute: 1080,
      closesAtMinute: 2880,
    };
    const itinerary = itineraryOf(
      {
        "2026-12-12": [
          { stopId: s1, placeId: "p017", startMinute: 2700, endMinute: 2850 },
        ],
      },
      [late],
    );
    expect(
      addStop(itinerary, late, { placeId: "p001", durationMin: 60 }),
    ).toEqual({ ok: false, reason: "timeOutOfRange" });
  });

  it("selects and clears an option for chosen participants", () => {
    const position = { date: "2026-12-12", index: 0 };
    let itinerary = itineraryOf({
      "2026-12-12": [
        {
          stopId: s1,
          placeId: "p002",
          startMinute: 540,
          endMinute: 630,
          selections: { [linh]: ["p002-m1"] },
        },
      ],
    });
    itinerary = setOption(itinerary, position, [minh], "p002-m2", true);
    expect(itinerary[0].stops[0].selections).toEqual([
      { participantId: linh, optionIds: ["p002-m1"] },
      { participantId: minh, optionIds: ["p002-m2"] },
    ]);

    itinerary = setOption(itinerary, position, [linh, minh], "p002-m1", true);
    itinerary = setOption(itinerary, position, [linh, minh], "p002-m1", false);
    itinerary = setOption(itinerary, position, [minh], "p002-m2", false);
    // A participant left with no options has no selection entry.
    expect(itinerary[0].stops[0].selections).toEqual([]);
  });

  it("reorders a stop past others both ways, keeping identities and times", () => {
    const four = twelveStops().slice(0, 4);
    const ids = four.map((stop) => stop.stopId);
    const itinerary = itineraryOf({ "2026-12-12": four });
    const date = "2026-12-12";

    const down = reorderStop(itinerary, { date, index: 0 }, 3);
    expect(down[0].stops.map((stop) => stop.stopId)).toEqual([
      ids[1],
      ids[2],
      ids[3],
      ids[0],
    ]);
    expect(down[0].stops[3]).toEqual(itinerary[0].stops[0]);

    const up = reorderStop(itinerary, { date, index: 3 }, 1);
    expect(up[0].stops.map((stop) => stop.stopId)).toEqual([
      ids[0],
      ids[3],
      ids[1],
      ids[2],
    ]);
    expect(up[0].stops.map((stop) => stop.startMinute)).toEqual([
      480, 570, 510, 540,
    ]);

    expect(reorderStop(itinerary, { date, index: 2 }, 2)).toEqual(itinerary);
    expect(() => reorderStop(itinerary, { date, index: 0 }, 4)).toThrow(
      RangeError,
    );
  });
});
