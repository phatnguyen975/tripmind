import { describe, expect, it } from "vitest";
import { ApiError } from "@/shared/api";
import {
  agentLimitStatus,
  describeAgentLimitProblem,
  formatAgentLimitTime,
  readDailyLimitEntry,
} from "./agentUsageLimits";

const currentLimit = {
  scope: "group",
  dailyLimit: 12,
  defaultLimit: 10,
  isDefault: false,
  revision: 4,
  lastChangedAt: "2026-12-20T03:00:00Z",
};

const apiError = (status: number, name: string, extra: object = {}) =>
  new ApiError({
    type: `urn:tripmind:problem:${name}`,
    title: name,
    status,
    detail: name,
    ...extra,
  });

const stale = (extra: object = { currentLimit }) =>
  apiError(409, "agent-usage-limit-revision-stale", extra);

describe("readDailyLimitEntry", () => {
  it("accepts every whole number from 0 to 100", () => {
    for (let value = 0; value <= 100; value += 1) {
      expect(readDailyLimitEntry(String(value))).toEqual({
        kind: "valid",
        value,
      });
    }
    expect(readDailyLimitEntry(" 8 ")).toEqual({ kind: "valid", value: 8 });
  });

  it.each(["", "   "])("asks for a value when the entry is %j", (entry) => {
    expect(readDailyLimitEntry(entry)).toEqual({ kind: "required" });
  });

  it.each(["2.5", "-1", "101", "1e2", "0x10", "+5", "ten"])(
    "rejects %j",
    (entry) => {
      expect(readDailyLimitEntry(entry)).toEqual({ kind: "invalid" });
    },
  );
});

describe("agentLimitStatus", () => {
  it.each([
    [0, false, "paused"],
    [0, true, "paused"],
    [5, true, "default"],
    [8, false, "changed"],
    [5, false, "changed"],
  ])("shows %i (default: %s) as %s", (dailyLimit, isDefault, status) => {
    expect(agentLimitStatus({ dailyLimit, isDefault })).toBe(status);
  });
});

describe("describeAgentLimitProblem", () => {
  it("reports a signed-out session", () => {
    expect(describeAgentLimitProblem(apiError(401, "unauthenticated"))).toEqual(
      { kind: "signedOut" },
    );
  });

  it("reports a forbidden account", () => {
    expect(describeAgentLimitProblem(apiError(403, "access-denied"))).toEqual({
      kind: "forbidden",
    });
  });

  it("returns the pointers of rejected fields", () => {
    const error = apiError(422, "invalid-input", {
      errors: [
        { pointer: "/dailyLimit", code: "invalid", message: "0 to 100." },
      ],
    });
    expect(describeAgentLimitProblem(error)).toEqual({
      kind: "invalidInput",
      pointers: ["/dailyLimit"],
    });
  });

  it("returns the current limit of a stale revision", () => {
    expect(describeAgentLimitProblem(stale(), 9)).toEqual({
      kind: "conflict",
      currentLimit,
    });
  });

  it("treats a stale revision already at the intended value as applied", () => {
    expect(describeAgentLimitProblem(stale(), 12)).toEqual({
      kind: "alreadyAtValue",
      currentLimit,
    });
  });

  it.each([
    ["a rejected query", apiError(400, "invalid-planning-query")],
    ["a server error", apiError(500, "internal-error")],
    ["a network failure", new TypeError("Failed to fetch")],
    ["a stale problem without the limit", stale({})],
    ["an unrelated 403", apiError(403, "other")],
  ])("offers a retry after %s", (_name, error) => {
    expect(describeAgentLimitProblem(error, 12)).toEqual({ kind: "retryable" });
  });
});

describe("formatAgentLimitTime", () => {
  it.each([
    ["vi" as const, "00:00 ngày 21/12/2026"],
    ["en" as const, "00:00 on 21 Dec 2026"],
  ])("shows Ho Chi Minh City time on one line in %s", (locale, text) => {
    expect(formatAgentLimitTime("2026-12-20T17:00:00Z", locale)).toBe(text);
  });
});
