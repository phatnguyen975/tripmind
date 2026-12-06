import { describe, expect, it } from "vitest";
import { formatVnd } from "./formatVnd";

describe("group VND amounts", () => {
  it.each([
    ["vi", 4000000, "4.000.000\u00a0₫"],
    ["en", 4000000, "₫4,000,000"],
    ["vi", 1000, "1.000\u00a0₫"],
    ["en", 1000, "₫1,000"],
    ["vi", 1000000000, "1.000.000.000\u00a0₫"],
    ["en", 1000000000, "₫1,000,000,000"],
  ] as const)("formats %s %i", (locale, amount, expected) => {
    expect(formatVnd(amount, locale)).toBe(expected);
  });
});
