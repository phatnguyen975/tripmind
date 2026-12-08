import { describe, expect, it } from "vitest";
import { formatMinute } from "./stopTime";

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
