import { afterEach, describe, expect, it, vi } from "vitest";
import { getOpenNow } from "./openNow";

describe("Open now in Ho Chi Minh City (T04.1-F)", () => {
  afterEach(() => {
    vi.useRealTimers();
    vi.unstubAllEnvs();
  });

  it("returns the local weekday and time", () => {
    // Monday 2026-12-07 10:05 in Ho Chi Minh City (UTC+7).
    expect(getOpenNow(new Date("2026-12-07T03:05:00Z"))).toEqual({
      weekday: "mon",
      time: "10:05",
    });
  });

  it("crosses local midnight into the next weekday", () => {
    // Sunday 2026-12-06 18:30Z is already Monday 01:30 in Ho Chi Minh City.
    expect(getOpenNow(new Date("2026-12-06T18:30:00Z"))).toEqual({
      weekday: "mon",
      time: "01:30",
    });
  });

  it("shows midnight as 00:00 and never 24:00", () => {
    expect(getOpenNow(new Date("2026-12-06T17:00:00Z"))).toEqual({
      weekday: "mon",
      time: "00:00",
    });
    expect(getOpenNow(new Date("2026-12-07T16:59:00Z"))).toEqual({
      weekday: "mon",
      time: "23:59",
    });
  });

  it("covers every weekday code", () => {
    const codes = Array.from(
      { length: 7 },
      (_, offset) =>
        getOpenNow(new Date(Date.UTC(2026, 11, 7 + offset, 5, 0))).weekday,
    );

    expect(codes).toEqual(["mon", "tue", "wed", "thu", "fri", "sat", "sun"]);
  });

  it("does not depend on the browser time zone", () => {
    for (const zone of ["America/Los_Angeles", "Pacific/Kiritimati", "UTC"]) {
      vi.stubEnv("TZ", zone);

      expect(getOpenNow(new Date("2026-12-06T18:30:00Z"))).toEqual({
        weekday: "mon",
        time: "01:30",
      });
    }
  });

  it("reads the current time from a controlled clock by default", () => {
    vi.useFakeTimers();
    vi.setSystemTime(new Date("2026-12-06T18:30:00Z"));

    expect(getOpenNow()).toEqual({ weekday: "mon", time: "01:30" });
  });
});
