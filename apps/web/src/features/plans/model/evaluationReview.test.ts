import { describe, expect, it } from "vitest";
import {
  an,
  evaluationBody,
  linh,
  minh,
  personEstimate,
  plannerSession,
  stopUuid,
  violationBody,
  warningBody,
  type StopFixture,
} from "../../../../tests/support/plans";
import {
  evaluationSchema,
  planningSessionSchema,
} from "../api/planningSchemas";
import { reviewEvaluation } from "./evaluationReview";

const stopA = stopUuid(1);
const stopB = stopUuid(2);
const unknownStop = stopUuid(9);

const stop = (stopId: string, placeId: string): StopFixture => ({
  stopId,
  placeId,
  startMinute: 540,
  endMinute: 600,
});

// A draft with one stop inside the trip and one on a date outside it.
const draft = planningSessionSchema.parse(
  plannerSession({
    itinerary: {
      "2026-12-12": [stop(stopA, "p002")],
      "2026-12-20": [stop(stopB, "p015")],
    },
  }),
).draft;

const review = (
  evaluation: Record<string, unknown>,
  evaluationStatus: "available" | "unavailable" | "closed" = "available",
) =>
  reviewEvaluation({
    evaluationStatus,
    evaluation: evaluationSchema.parse(evaluation),
    draft,
  });

describe("reviewEvaluation: amounts", () => {
  it("gives Linh's AC-020 evaluation one complete row of 90,000 VND", () => {
    const result = review(evaluationBody());
    expect(result.people).toEqual([
      {
        participantId: linh,
        name: "Linh",
        amountVnd: 90000,
        incomplete: false,
        overCap: false,
      },
    ]);
    expect(result.total).toEqual({
      amountVnd: 90000,
      budgetVnd: 1000000,
      budgetKind: "individual",
      overBudget: false,
      meterValue: 90000,
    });
    expect(result.releaseVersion).toBe("hcm-r1");
    expect(result.problemCount).toBe(0);
    expect(result.saveBlocker).toBeNull();
  });

  it("marks a person incomplete and keeps the unresolved charge on its stop", () => {
    const unresolved = violationBody(
      "visitChargeUnresolved",
      "The entry charge at this place can't be established.",
      { stopId: stopB, date: "2026-12-20", participantId: linh },
    );
    const result = review(
      evaluationBody({
        participants: [personEstimate({ id: linh, complete: false })],
        stops: [
          {
            stopId: stopB,
            costs: [
              {
                participantId: linh,
                visitChargeVnd: null,
                addOnsVnd: 0,
                totalVnd: null,
              },
            ],
          },
        ],
        violations: [unresolved],
        saveable: false,
      }),
    );
    expect(result.people[0]).toMatchObject({ name: "Linh", incomplete: true });
    expect(result.stopNotes[stopB]?.violations.map((v) => v.code)).toEqual([
      "visitChargeUnresolved",
    ]);
  });

  it("flags only the person over the applicable cap, and holds no cap value", () => {
    const result = review(
      evaluationBody({
        budget: { kind: "group", amountVnd: 3000000 },
        participants: [
          personEstimate({
            id: linh,
            estimateVnd: 850000,
            exceedsApplicableCap: true,
          }),
          personEstimate({ id: minh, estimateVnd: 400000 }),
        ],
        totalVnd: 1250000,
      }),
    );
    expect(result.people.map(({ name, overCap }) => [name, overCap])).toEqual([
      ["Linh", true],
      ["Minh", false],
    ]);
    // The only amounts are estimates, the total and the budget.
    expect(Object.keys(result.people[0] ?? {}).sort()).toEqual([
      "amountVnd",
      "incomplete",
      "name",
      "overCap",
      "participantId",
    ]);
    expect(Object.keys(result.total ?? {}).sort()).toEqual([
      "amountVnd",
      "budgetKind",
      "budgetVnd",
      "meterValue",
      "overBudget",
    ]);
  });

  it("flags no one in the AC-026 evaluation of two 850,000 VND estimates", () => {
    const result = review(
      evaluationBody({
        budget: { kind: "group", amountVnd: 3000000 },
        participants: [
          personEstimate({ id: linh, estimateVnd: 850000 }),
          personEstimate({ id: minh, estimateVnd: 850000 }),
        ],
        totalVnd: 1700000,
      }),
    );
    expect(result.people.some((person) => person.overCap)).toBe(false);
    expect(result.people.some((person) => person.incomplete)).toBe(false);
    expect(result.problems).toEqual([]);
    expect(result.total?.overBudget).toBe(false);
  });

  it("is over budget at 3,000,001 VND of 3,000,000 VND with the meter clamped", () => {
    const group = { kind: "group", amountVnd: 3000000 };
    const over = review(evaluationBody({ budget: group, totalVnd: 3000001 }));
    expect(over.total).toMatchObject({
      overBudget: true,
      meterValue: 3000000,
      budgetVnd: 3000000,
      amountVnd: 3000001,
    });
    const exact = review(evaluationBody({ budget: group, totalVnd: 3000000 }));
    expect(exact.total).toMatchObject({
      overBudget: false,
      meterValue: 3000000,
    });
  });
});

describe("reviewEvaluation: problems", () => {
  it("places a violation on its stop, including a stop on a date outside the trip", () => {
    const result = review(
      evaluationBody({
        violations: [
          violationBody("openingPeriod", "Open 09:00–11:00 only.", {
            stopId: stopA,
            date: "2026-12-12",
          }),
          violationBody("outsideTripDates", "This date left the trip.", {
            stopId: stopB,
            date: "2026-12-20",
          }),
        ],
        saveable: false,
      }),
    );
    expect(result.stopNotes[stopA]?.violations).toHaveLength(1);
    expect(result.stopNotes[stopB]?.violations).toHaveLength(1);
    expect(result.problems.map((p) => [p.code, p.goToStopId])).toEqual([
      ["openingPeriod", stopA],
      ["outsideTripDates", stopB],
    ]);
    expect(result.problemCount).toBe(2);
  });

  it("keeps plan-level violations without a target, including a stop not in the draft", () => {
    const result = review(
      evaluationBody({
        violations: [
          violationBody("scheduleEmpty", "Add at least one stop."),
          violationBody("groupBudgetExceeded", "Above the group budget."),
          violationBody("participantCapExceeded", "Above a personal cap."),
          violationBody("travelGap", "Leave more time.", {
            stopId: unknownStop,
          }),
        ],
        saveable: false,
      }),
    );
    expect(result.problems.map((p) => p.goToStopId)).toEqual([
      null,
      null,
      null,
      null,
    ]);
    expect(result.problems).toHaveLength(4);
    expect(result.stopNotes).toEqual({});
  });

  it("keeps the message of a code it does not know and the civil date of a warning", () => {
    const result = review(
      evaluationBody({
        violations: [violationBody("somethingNew", "A rule added later.")],
        warnings: [
          warningBody(
            "holidayHoursUnverified",
            "Holiday hours are not verified.",
            { stopId: stopA, date: "2026-12-31", civilDate: "2027-01-01" },
          ),
        ],
        saveable: false,
      }),
    );
    expect(result.problems[0]).toMatchObject({
      code: "somethingNew",
      message: "A rule added later.",
    });
    expect(result.warnings[0]).toMatchObject({
      code: "holidayHoursUnverified",
      civilDate: "2027-01-01",
      goToStopId: null,
    });
    expect(result.stopNotes[stopA]?.warnings).toHaveLength(1);
  });

  it("keeps a warning whose stop is not in the draft at plan level", () => {
    const result = review(
      evaluationBody({
        warnings: [
          warningBody("forecastUnavailable", "No forecast.", {
            stopId: unknownStop,
          }),
        ],
      }),
    );
    expect(result.warnings).toHaveLength(1);
    expect(result.stopNotes).toEqual({});
  });
});

describe("reviewEvaluation: saving", () => {
  it("lets a session without violations save, with or without warnings", () => {
    const warning = warningBody("forecastUnavailable", "No forecast.", {
      stopId: stopA,
    });
    expect(
      review(evaluationBody({ warnings: [warning] })).saveBlocker,
    ).toBeNull();
  });

  it("blocks Save while any violation remains", () => {
    const result = review(
      evaluationBody({
        violations: [violationBody("scheduleEmpty", "Add a stop.")],
        saveable: false,
      }),
    );
    expect(result.saveBlocker).toBe("problems");
  });

  it("blocks Save for a closed session and for unavailable checks", () => {
    const closed = reviewEvaluation({
      evaluationStatus: "closed",
      evaluation: null,
      draft,
    });
    expect(closed).toMatchObject({
      saveBlocker: "closed",
      people: [],
      total: null,
      problemCount: 0,
    });
    const unavailable = reviewEvaluation({
      evaluationStatus: "unavailable",
      evaluation: null,
      draft,
    });
    expect(unavailable).toMatchObject({
      saveBlocker: "unavailable",
      problems: [],
      total: null,
    });
  });

  it("names the closed state before the others", () => {
    const result = reviewEvaluation({
      evaluationStatus: "closed",
      evaluation: evaluationSchema.parse(
        evaluationBody({
          violations: [violationBody("scheduleEmpty", "Add a stop.")],
        }),
      ),
      draft,
    });
    expect(result.saveBlocker).toBe("closed");
  });

  it("accepts a group of three people in order", () => {
    const result = review(
      evaluationBody({
        budget: { kind: "group", amountVnd: 3000000 },
        participants: [
          personEstimate({ id: linh }),
          personEstimate({ id: minh }),
          personEstimate({ id: an }),
        ],
      }),
    );
    expect(result.people.map((p) => p.name)).toEqual(["Linh", "Minh", "An"]);
  });
});
