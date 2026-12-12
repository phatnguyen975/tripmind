import { describe, expect, it } from "vitest";
import {
  evaluationBody,
  linh,
  minh,
  personEstimate,
  plannerSession,
  stopUuid,
} from "../../../../tests/support/plans";
import { planningSessionSchema } from "../api/planningSchemas";
import { reviewEvaluation } from "./evaluationReview";

const museum = stopUuid(1);
const church = stopUuid(2);
const gone = stopUuid(9);

const cost = (participantId: string, totalVnd: number | null) => ({
  participantId,
  visitChargeVnd: totalVnd,
  addOnsVnd: 0,
  totalVnd,
});

function review(evaluation: Record<string, unknown> | null) {
  const body = plannerSession({
    mode: "agent",
    scope: "group",
    itinerary: {
      "2026-12-12": [
        {
          stopId: museum,
          placeId: "p002",
          startMinute: 540,
          endMinute: 600,
        },
        {
          stopId: church,
          placeId: "p015",
          startMinute: 660,
          endMinute: 720,
        },
      ],
    },
  });
  const session = planningSessionSchema.parse({ ...body, evaluation });
  return reviewEvaluation(session);
}

const evaluated = () =>
  evaluationBody({
    participants: [
      personEstimate({ id: linh, estimateVnd: 100000 }),
      personEstimate({ id: minh, complete: false }),
    ],
    stops: [
      // Listed in another order than the participants.
      { stopId: museum, costs: [cost(minh, 70000), cost(linh, 100000)] },
      { stopId: church, costs: [cost(linh, 0), cost(minh, null)] },
      { stopId: gone, costs: [cost(minh, null)] },
    ],
  });

describe("amounts at each stop", () => {
  it("lists each draft stop's amounts in participant order", () => {
    expect(review(evaluated()).stopCosts).toEqual({
      [museum]: [
        { participantId: linh, name: "Linh", amountVnd: 100000 },
        { participantId: minh, name: "Minh", amountVnd: 70000 },
      ],
      [church]: [
        { participantId: linh, name: "Linh", amountVnd: 0 },
        { participantId: minh, name: "Minh", amountVnd: null },
      ],
    });
  });

  it("names the draft stops whose amount is unknown, by participant", () => {
    expect(review(evaluated()).unknownCostStops).toEqual({
      [minh]: [church],
    });
  });
});
