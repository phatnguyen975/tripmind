import { describe, expect, it } from "vitest";
import { readResetToken, removeResetToken } from "./resetToken";

describe("reset token URL handling", () => {
  it("reads and trims a token from the query string", () => {
    expect(readResetToken("?token=%20example-token%20")).toBe("example-token");
  });

  it("returns null for a missing, blank, or oversized token", () => {
    expect(readResetToken("")).toBeNull();
    expect(readResetToken("?token=")).toBeNull();
    expect(readResetToken("?token=%20%20")).toBeNull();
    expect(readResetToken(`?token=${"a".repeat(8193)}`)).toBeNull();
  });

  it("removes the token while preserving other query parameters", () => {
    expect(removeResetToken("?token=secret&locale=vi")).toBe("?locale=vi");
    expect(removeResetToken("?locale=vi&token=secret")).toBe("?locale=vi");
  });

  it("removes the token when it is the only query parameter", () => {
    expect(removeResetToken("?token=secret")).toBe("");
    expect(removeResetToken("?token=secret&")).toBe("");
  });

  it("leaves a query string without a token unchanged", () => {
    expect(removeResetToken("?locale=vi")).toBe("?locale=vi");
    expect(removeResetToken("")).toBe("");
  });
});
