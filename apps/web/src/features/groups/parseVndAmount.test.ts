import { describe, expect, it } from "vitest";
import { parseVndAmount } from "./parseVndAmount";

describe("parseVndAmount", () => {
  it.each([
    ["1000", 1000],
    ["1,000", 1000],
    ["1.000", 1000],
    ["1 000 000 000", 1000000000],
    ["1,000,000,000", 1000000000],
    ["4.000.000 ₫", 4000000],
    ["4.000.000 ₫", 4000000],
    ["₫4,000,000", 4000000],
    ["  900000  ", 900000],
    ["1 000", 1000],
    ["12.345.678", 12345678],
  ])("accepts %j", (text, amount) => {
    expect(parseVndAmount(text)).toBe(amount);
  });

  it.each([
    "999",
    "0",
    "-5,000",
    "1,500.5",
    "1.5",
    "12,34",
    "1,000.000",
    "1,000,000,001",
    "",
    "   ",
    "₫",
    "₫₫4,000",
    "abc",
    "1,00",
    "1,0000",
    "4.000.00",
    "1000.5",
    "1e6",
    "+5000",
    "1 000,000",
    "1,,000",
    ",000",
  ])("rejects %j", (text) => {
    expect(parseVndAmount(text)).toBeNull();
  });
});
