import { describe, expect, it } from "vitest";
import { formatDateTime } from "./formatDateTime";

describe("formatDateTime", () => {
  it("shows an instant in Ho Chi Minh City time in Vietnamese", () => {
    expect(formatDateTime("2026-12-13T02:00:00Z", "vi")).toBe(
      "09:00 13 thg 12, 2026",
    );
  });

  it("shows an instant in Ho Chi Minh City time in English", () => {
    expect(formatDateTime("2026-12-13T02:00:00Z", "en")).toBe(
      "Dec 13, 2026, 9:00 AM",
    );
  });

  it("rolls over to the next day when Ho Chi Minh City is ahead of UTC", () => {
    expect(formatDateTime("2026-12-13T20:30:00Z", "en")).toBe(
      "Dec 14, 2026, 3:30 AM",
    );
  });
});
