import { describe, expect, it } from "vitest";
import {
  linh,
  plannerSession,
  stopUuid,
} from "../../../../tests/support/plans";
import { planningSessionSchema } from "./planningSchemas";

const runId = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
const earlierRunId = "7b1e9c3a-5d2f-4a6b-8c0e-2f4a6c8e0b13";

const withOption = plannerSession({
  itinerary: {
    "2026-12-12": [
      {
        stopId: stopUuid(1),
        placeId: "p015",
        startMinute: 540,
        endMinute: 600,
        selections: { [linh]: ["p015-m2"] },
      },
    ],
  },
});

/** The same session with `quantity` added to every selected option. */
const quantified = (quantity: number) => ({
  ...withOption,
  draft: {
    ...withOption.draft,
    itinerary: withOption.draft.itinerary.map((day) => ({
      ...day,
      stops: day.stops.map((stop) => ({
        ...stop,
        selections: stop.selections.map((selection) => ({
          ...selection,
          options: selection.options.map((option) => ({
            ...option,
            quantity,
          })),
        })),
      })),
    })),
  },
});

describe("planningSessionSchema", () => {
  it("keeps the mode, run pointers and quantities of an Agent session", () => {
    const agent = {
      ...quantified(2),
      mode: "agent",
      currentRunId: runId,
      draftRunId: earlierRunId,
    };
    expect(planningSessionSchema.parse(agent)).toStrictEqual(agent);
  });

  it("reads a Manual session unchanged, an option without quantity as one unit", () => {
    expect(planningSessionSchema.parse(withOption)).toStrictEqual(
      quantified(1),
    );
  });

  it("rejects a mode that is neither manual nor agent", () => {
    expect(
      planningSessionSchema.safeParse({ ...plannerSession(), mode: "auto" })
        .success,
    ).toBe(false);
  });
});
