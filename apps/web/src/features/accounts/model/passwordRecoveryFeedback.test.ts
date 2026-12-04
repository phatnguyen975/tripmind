import { describe, expect, it } from "vitest";
import { getAccountMessages } from "../locales/messages";
import { formatRecoveryRateLimit } from "./passwordRecoveryFeedback";

describe("recovery rate-limit feedback", () => {
  it("uses the base guidance when Retry-After is unavailable", () => {
    const messages = getAccountMessages("vi");

    expect(formatRecoveryRateLimit(messages)).toBe(
      messages.recoveryRateLimited,
    );
    expect(formatRecoveryRateLimit(messages, 0)).toBe(
      messages.recoveryRateLimited,
    );
  });

  it("includes the localized retry delay when Retry-After is available", () => {
    const messages = getAccountMessages("en");

    expect(formatRecoveryRateLimit(messages, 25)).toBe(
      "Too many requests. Try again in 25 seconds.",
    );
  });
});
