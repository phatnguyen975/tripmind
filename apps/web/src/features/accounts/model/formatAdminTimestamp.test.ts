import { describe, expect, it } from "vitest";
import { formatAdminTimestamp } from "./formatAdminTimestamp";

describe("formatAdminTimestamp", () => {
  it("formats UTC instant in Asia/Ho_Chi_Minh as dd/mm/yyyy hh:mm:ss for vi", () => {
    // 2026-12-09T02:05:09Z -> 2026-12-09 09:05:09 (+07:00)
    expect(formatAdminTimestamp("2026-12-09T02:05:09Z", "vi")).toBe(
      "09/12/2026 09:05:09",
    );
  });

  it("formats UTC instant in Asia/Ho_Chi_Minh as yyyy-mm-dd hh:mm:ss for en", () => {
    expect(formatAdminTimestamp("2026-12-09T02:05:09Z", "en")).toBe(
      "2026-12-09 09:05:09",
    );
  });

  it("returns placeholder when timestamp is null", () => {
    expect(formatAdminTimestamp(null, "vi")).toBe("—");
    expect(formatAdminTimestamp(null, "en")).toBe("—");
  });
});
