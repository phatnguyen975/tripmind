import { describe, expect, it } from "vitest";
import {
  groupAgentReport,
  individualManualReport,
} from "../../../../tests/support/stopFeedbackFixtures";
import { stopReportPage, travelerStopReport } from "./stopReportSchemas";

const accepts = (value: unknown) => travelerStopReport.safeParse(value).success;

describe("traveler stop report", () => {
  it.each([
    ["an individual Manual Mode", individualManualReport],
    ["a group Agent Mode", groupAgentReport],
  ])("accepts the contract example of %s report", (_, example) => {
    expect(travelerStopReport.safeParse(example).data).toEqual(example);
  });

  it.each(Object.keys(individualManualReport))(
    "rejects a report without %s",
    (field) => {
      const incomplete: Record<string, unknown> = { ...individualManualReport };
      delete incomplete[field];

      expect(accepts(individualManualReport)).toBe(true);
      expect(accepts(incomplete)).toBe(false);
    },
  );

  it("accepts a place without an English name", () => {
    const { stop } = individualManualReport;
    const report = {
      ...individualManualReport,
      stop: { ...stop, place: { ...stop.place, nameEn: null } },
    };

    expect(travelerStopReport.safeParse(report).data).toEqual(report);
  });

  it("rejects an unsupported reason", () => {
    expect(accepts(individualManualReport)).toBe(true);
    expect(accepts({ ...individualManualReport, reason: "crowded" })).toBe(
      false,
    );
  });
});

describe("stop report page", () => {
  const page = (items: unknown[], nextCursor: unknown) =>
    stopReportPage.safeParse({ items, nextCursor }).success;

  it("accepts a next cursor that is a non-empty string or null", () => {
    expect(page([individualManualReport], "next")).toBe(true);
    expect(page([], null)).toBe(true);
    expect(page([], "")).toBe(false);
    expect(page([], undefined)).toBe(false);
  });

  it("rejects more than 50 items", () => {
    const items = (count: number) =>
      Array.from({ length: count }, () => individualManualReport);

    expect(page(items(50), null)).toBe(true);
    expect(page(items(51), null)).toBe(false);
  });
});
