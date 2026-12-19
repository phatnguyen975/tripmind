import { describe, expect, it } from "vitest";
import { formatVisitTime } from "./formatVisitTime";

// Intl puts a narrow no-break space before AM.
const plain = (text: string) => text.replace(/\s/g, " ");

describe("formatVisitTime", () => {
  it.each([
    ["vi", 540, "09:00 1 thg 1, 2027"],
    ["en", 540, "Jan 1, 2027, 9:00 AM"],
    // Minutes from 1440 fall on the next local date.
    ["vi", 1500, "01:00 2 thg 1, 2027"],
  ] as const)("shows in %s minute %i of the date", (locale, minute, text) => {
    expect(plain(formatVisitTime("2027-01-01", minute, locale))).toBe(text);
  });
});
