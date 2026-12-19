import { describe, expect, it } from "vitest";
import {
  itineraryRevisitingCathedral,
  scheduleDetail,
} from "../../../../tests/support/schedules";
import { schedule } from "../api/scheduleSchemas";
import { labelStops } from "./stopLabels";

const itineraryOf = (overrides: Record<string, unknown> = {}) =>
  schedule.parse(scheduleDetail(overrides)).itinerary;

describe("labelStops", () => {
  it("names each stop by its place, in itinerary order", () => {
    expect([...labelStops(itineraryOf(), "vi").values()]).toEqual([
      "Nhà thờ Đức Bà Sài Gòn",
      "Bến Nhà Rồng",
      "Chợ Bến Thành",
    ]);
  });

  it("adds the start of each visit to a place visited twice", () => {
    const itinerary = itineraryOf({
      itinerary: itineraryRevisitingCathedral(),
    });

    expect([...labelStops(itinerary, "vi").values()]).toEqual([
      "Nhà thờ Đức Bà Sài Gòn (09:00 12 thg 12, 2026)",
      "Bến Nhà Rồng",
      "Nhà thờ Đức Bà Sài Gòn (23:30 13 thg 12, 2026)",
    ]);
  });
});
