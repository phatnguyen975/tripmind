import { describe, expect, it } from "vitest";
import { clockTime, formatMinute, timeToMinute } from "./stopTime";

const sameDay = { opensAtMinute: 480, closesAtMinute: 1260 };
const overnight = { opensAtMinute: 1080, closesAtMinute: 1560 };

describe("stop times", () => {
  it.each([
    [570, "09:30"],
    [0, "00:00"],
    [1500, "01:00"],
    [2880, "00:00"],
  ])("shows minute %i as %s in a time field", (minute, expected) => {
    expect(clockTime(minute)).toBe(expected);
  });

  it("marks a time after midnight with the next day, in both languages", () => {
    expect(formatMinute(1500, "en")).toBe("01:00 (+1 day)");
    expect(formatMinute(1500, "vi")).toBe("01:00 (+1 ngày)");
    expect(formatMinute(1439, "en")).toBe("23:59");
    expect(formatMinute(1440, "en")).toBe("00:00 (+1 day)");
  });

  it("maps a time before the opening of a window that ends the next day to the next day", () => {
    expect(timeToMinute("01:00", overnight)).toBe(1500);
    expect(timeToMinute("02:00", overnight)).toBe(1560);
    expect(timeToMinute("19:00", overnight)).toBe(1140);
  });

  it("keeps a time on its own date when the next day would not fit the window", () => {
    expect(timeToMinute("17:00", overnight)).toBe(1020);
    expect(timeToMinute("07:00", sameDay)).toBe(420);
    expect(timeToMinute("09:30", sameDay)).toBe(570);
  });

  it("keeps a time on its own date for a stop on a date without a window", () => {
    expect(timeToMinute("01:00", null)).toBe(60);
  });

  it.each(["", "9:30", "24:00", "09:60", "ab:cd"])(
    "refuses the time field value %j",
    (value) => {
      expect(timeToMinute(value, sameDay)).toBeNull();
    },
  );
});

describe("formatMinute", () => {
  it.each([
    [0, "00:00"],
    [540, "09:00"],
    [1260, "21:00"],
    [1439, "23:59"],
  ])("shows minute %i as %s on the trip date", (minute, text) => {
    expect(formatMinute(minute, "vi")).toBe(text);
    expect(formatMinute(minute, "en")).toBe(text);
  });

  it("marks a minute on the next local date in each language", () => {
    expect(formatMinute(1440, "vi")).toBe("00:00 (+1 ngày)");
    expect(formatMinute(1470, "en")).toBe("00:30 (+1 day)");
    expect(formatMinute(2879, "en")).toBe("23:59 (+1 day)");
  });
});
