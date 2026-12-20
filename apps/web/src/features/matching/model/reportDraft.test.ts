import { describe, expect, it } from "vitest";
import { REPORT_REASON_MAX_LENGTH, validateReportReason } from "./reportDraft";

describe("validateReportReason", () => {
  it("accepts nonblank trimmed text within 500 characters", () => {
    expect(validateReportReason("  Fake profile  ")).toEqual({
      ok: true,
      trimmed: "Fake profile",
    });
    expect(validateReportReason("a".repeat(REPORT_REASON_MAX_LENGTH))).toEqual({
      ok: true,
      trimmed: "a".repeat(REPORT_REASON_MAX_LENGTH),
    });
  });

  it("rejects blank or whitespace-only text", () => {
    expect(validateReportReason("")).toEqual({ ok: false, error: "required" });
    expect(validateReportReason("   \n\t  ")).toEqual({
      ok: false,
      error: "required",
    });
  });

  it("rejects text longer than 500 trimmed characters", () => {
    expect(
      validateReportReason("a".repeat(REPORT_REASON_MAX_LENGTH + 1)),
    ).toEqual({ ok: false, error: "tooLong" });
  });
});
