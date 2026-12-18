import { describe, expect, it } from "vitest";
import type { Schedule } from "../api/scheduleSchemas";
import {
  addStopToDay,
  hydrateSharedScheduleProposal,
  isProposalDirty,
  moveStopToDay,
  removeStop,
  reorderStop,
  replaceStopPlace,
  resetSharedScheduleProposal,
  updateParticipantSelections,
  updateStopTime,
} from "./sharedScheduleEdits";

const participantA = "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81";
const participantB = "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13";
const stop1Id = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
const stop2Id = "7c9e1a3b-5d7f-4b9c-8e2a-4f6b8d0c2e35";

function makeSchedule(overrides: Partial<Schedule> = {}): Schedule {
  return {
    scheduleId: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
    revision: 4,
    sharedEdit: { revision: 4, state: "editable" },
    mode: "manual",
    scope: "group",
    group: { groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", name: "Saigon" },
    creatorDisplayName: "Minh",
    savedAt: "2026-12-07T03:10:00Z",
    release: { version: "hcm-r1" },
    days: [
      { date: "2027-01-01", opensAtMinute: 480, closesAtMinute: 1260 },
      { date: "2027-01-02", opensAtMinute: 480, closesAtMinute: 1260 },
    ],
    startingPlace: {
      placeId: "p017",
      nameVi: "Phố đi bộ Nguyễn Huệ",
      nameEn: "Nguyen Hue Walking Street",
      indoorOutdoor: "outdoor",
      available: true,
    },
    participants: [
      { participantId: participantA, displayName: "Linh", estimateVnd: 40000 },
      { participantId: participantB, displayName: "Minh", estimateVnd: 40000 },
    ],
    itinerary: [
      {
        date: "2027-01-01",
        stops: [
          {
            stopId: stop1Id,
            place: {
              placeId: "p015",
              nameVi: "Bảo tàng",
              nameEn: "Museum",
              indoorOutdoor: "indoor",
              available: true,
            },
            startMinute: 540,
            endMinute: 600,
            selections: [
              {
                participantId: participantA,
                options: [
                  {
                    optionId: "p015-m1",
                    name: "Vé vào cổng",
                    priceVnd: 40000,
                    visitChargeRelation: "coversVisit",
                    available: true,
                  },
                ],
              },
            ],
          },
          {
            stopId: stop2Id,
            place: {
              placeId: "p016",
              nameVi: "Cà phê",
              nameEn: "Cafe",
              indoorOutdoor: "indoor",
              available: true,
            },
            startMinute: 630,
            endMinute: 690,
            selections: [],
          },
        ],
      },
    ],
    totalVnd: 80000,
    budgetAtAcceptanceVnd: 500000,
    warnings: [],
    budgetStatus: {
      state: "withinLimits",
      currentGroupBudgetVnd: 500000,
      exceededLimits: [],
      participantsOverCap: [],
    },
    ...overrides,
  };
}

describe("sharedScheduleEdits", () => {
  it("hydrates mode, revision, immutable trip inputs, and defaults omitted quantities to 1", () => {
    const proposal = hydrateSharedScheduleProposal(makeSchedule());
    expect(proposal.revision).toBe(4);
    expect(proposal.mode).toBe("manual");
    expect(proposal.days).toHaveLength(2);
    expect(proposal.itinerary).toHaveLength(2);
    expect(proposal.itinerary[1].stops).toEqual([]);
    expect(
      proposal.itinerary[0].stops[0].selections[0].options[0].quantity,
    ).toBe(1);
    expect(isProposalDirty(proposal)).toBe(false);
  });

  it("preserves Agent Mode quantities across hydration", () => {
    const agentSchedule = makeSchedule({
      mode: "agent",
      itinerary: [
        {
          date: "2027-01-01",
          stops: [
            {
              stopId: stop1Id,
              place: {
                placeId: "p015",
                nameVi: "Bảo tàng",
                nameEn: "Museum",
                indoorOutdoor: "indoor",
                available: true,
              },
              startMinute: 540,
              endMinute: 600,
              selections: [
                {
                  participantId: participantA,
                  options: [
                    {
                      optionId: "p015-m1",
                      name: "Vé vào cổng",
                      priceVnd: 40000,
                      visitChargeRelation: "coversVisit",
                      available: true,
                      quantity: 3,
                    },
                  ],
                },
              ],
            },
          ],
        },
      ],
    });
    const proposal = hydrateSharedScheduleProposal(agentSchedule);
    expect(proposal.mode).toBe("agent");
    expect(
      proposal.itinerary[0].stops[0].selections[0].options[0].quantity,
    ).toBe(3);
  });

  it("supports adding, replacing, reordering, moving days, and removing stops", () => {
    let proposal = hydrateSharedScheduleProposal(makeSchedule());

    // Reorder down
    proposal = reorderStop(proposal, stop1Id, "down");
    expect(proposal.itinerary[0].stops.map((s) => s.stopId)).toEqual([
      stop2Id,
      stop1Id,
    ]);
    expect(isProposalDirty(proposal)).toBe(true);

    // Move stop2 to day 2
    proposal = moveStopToDay(proposal, stop2Id, "2027-01-02");
    expect(proposal.itinerary[0].stops.map((s) => s.stopId)).toEqual([stop1Id]);
    expect(proposal.itinerary[1].stops.map((s) => s.stopId)).toEqual([stop2Id]);

    // Replace stop1 place
    proposal = replaceStopPlace(proposal, stop1Id, {
      placeId: "p099",
      nameVi: "Công viên",
      nameEn: "Park",
      indoorOutdoor: "outdoor",
      available: true,
    });
    expect(proposal.itinerary[0].stops[0].place.placeId).toBe("p099");
    expect(proposal.itinerary[0].stops[0].selections).toEqual([]);

    // Add a new stop to day 1
    proposal = addStopToDay(proposal, "2027-01-01", {
      placeId: "p020",
      nameVi: "Chợ Bến Thành",
      nameEn: "Ben Thanh Market",
      indoorOutdoor: "indoor",
      available: true,
    });
    expect(proposal.itinerary[0].stops).toHaveLength(2);

    // Remove all stops
    for (const day of proposal.itinerary) {
      for (const s of day.stops) {
        proposal = removeStop(proposal, s.stopId);
      }
    }
    expect(proposal.itinerary.every((d) => d.stops.length === 0)).toBe(true);

    // Reset restores accepted itinerary and clears dirty flag
    proposal = resetSharedScheduleProposal(proposal);
    expect(isProposalDirty(proposal)).toBe(false);
    expect(proposal.itinerary[0].stops.map((s) => s.stopId)).toEqual([
      stop1Id,
      stop2Id,
    ]);
  });

  it("updates stop start time, duration, and participant selections/quantities", () => {
    let proposal = hydrateSharedScheduleProposal(makeSchedule());
    proposal = updateStopTime(proposal, stop1Id, 600, 90);
    expect(proposal.itinerary[0].stops[0].startMinute).toBe(600);
    expect(proposal.itinerary[0].stops[0].endMinute).toBe(690);

    proposal = updateParticipantSelections(proposal, stop1Id, participantA, [
      {
        optionId: "p015-m2",
        name: "Audio guide",
        priceVnd: 20000,
        visitChargeRelation: "addOn",
        available: true,
        quantity: 2,
      },
    ]);
    expect(
      proposal.itinerary[0].stops[0].selections[0].options[0].quantity,
    ).toBe(2);
    expect(isProposalDirty(proposal)).toBe(true);
  });
});
