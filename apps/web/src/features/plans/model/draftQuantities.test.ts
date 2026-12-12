import { describe, expect, it } from "vitest";
import {
  linh,
  minh,
  plannerSession,
  stopUuid,
} from "../../../../tests/support/plans";
import { planningSessionSchema } from "../api/planningSchemas";
import {
  replaceStopPlace,
  setOption,
  setQuantity,
  toDraftRequest,
  toEditableItinerary,
} from "./draftEdits";

const dec12 = "2026-12-12";
const drinks = stopUuid(1);
const museum = stopUuid(2);
const first = { date: dec12, index: 0 };

/** Linh holds `units` parking fees; Minh holds one; the museum is untouched. */
function itinerary(units: number) {
  const body = plannerSession({
    mode: "agent",
    scope: "group",
    itinerary: {
      [dec12]: [
        {
          stopId: drinks,
          placeId: "p015",
          startMinute: 540,
          endMinute: 600,
          selections: { [linh]: ["p015-m2"], [minh]: ["p015-m2"] },
        },
        {
          stopId: museum,
          placeId: "p002",
          startMinute: 660,
          endMinute: 750,
          selections: { [linh]: ["p002-m1"] },
        },
      ],
    },
  });
  Object.assign(body.draft.itinerary[0]!.stops[0]!.selections[0]!.options[0]!, {
    quantity: units,
  });
  return toEditableItinerary(planningSessionSchema.parse(body).draft);
}

const selections = (days: ReturnType<typeof itinerary>, stop = 0) =>
  days[0]!.stops[stop]!.selections;

describe("Agent draft quantities", () => {
  it("carries the stored quantities other than one", () => {
    expect(selections(itinerary(3))).toEqual([
      {
        participantId: linh,
        optionIds: ["p015-m2"],
        quantities: { "p015-m2": 3 },
      },
      { participantId: minh, optionIds: ["p015-m2"] },
    ]);
    expect(selections(itinerary(3))[1]).not.toHaveProperty("quantities");
  });

  it("sets one person's quantity and drops the record at one", () => {
    const raised = setQuantity(itinerary(3), first, minh, "p015-m2", 4);
    expect(selections(raised)[0]!.quantities).toEqual({ "p015-m2": 3 });
    expect(selections(raised)[1]!.quantities).toEqual({ "p015-m2": 4 });
    const lowered = setQuantity(raised, first, linh, "p015-m2", 1);
    expect(selections(lowered)[0]).not.toHaveProperty("quantities");
    expect(selections(lowered)[1]!.quantities).toEqual({ "p015-m2": 4 });
  });

  it("writes an Agent draft as options with a quantity on every stop", () => {
    const request = toDraftRequest(4, itinerary(3), "agent");
    expect(request.itinerary[0]!.stops.map((stop) => stop.selections)).toEqual([
      [
        {
          participantId: linh,
          options: [{ optionId: "p015-m2", quantity: 3 }],
        },
        {
          participantId: minh,
          options: [{ optionId: "p015-m2", quantity: 1 }],
        },
      ],
      [
        {
          participantId: linh,
          options: [{ optionId: "p002-m1", quantity: 1 }],
        },
      ],
    ]);
    // Manual Mode keeps its unit selections from the same draft.
    expect(
      toDraftRequest(4, itinerary(3)).itinerary[0]!.stops[0]!.selections,
    ).toEqual([
      { participantId: linh, optionIds: ["p015-m2"] },
      { participantId: minh, optionIds: ["p015-m2"] },
    ]);
  });

  it("drops a quantity with its option or its replaced place", () => {
    const start = itinerary(3);
    expect(selections(start)[0]!.quantities).toEqual({ "p015-m2": 3 });
    const cleared = setOption(start, first, [linh], "p015-m2", false);
    const again = setOption(cleared, first, [linh], "p015-m2", true);
    expect(
      selections(again).find((item) => item.participantId === linh),
    ).toEqual({ participantId: linh, optionIds: ["p015-m2"] });
    expect(selections(replaceStopPlace(start, first, "p001"))).toEqual([]);
  });
});
