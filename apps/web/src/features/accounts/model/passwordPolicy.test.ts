import { describe, expect, it } from "vitest";
import { createNewPasswordSchema, isCompliantPassword } from "./passwordPolicy";

describe("password policy", () => {
  it("accepts a password with all required character classes", () => {
    expect(isCompliantPassword("Example1!")).toBe(true);
  });

  it("accepts Unicode letters and symbols that the backend accepts", () => {
    expect(isCompliantPassword("ẮẮẮắắắ1!")).toBe(true);
    expect(isCompliantPassword("Abcdef1😀")).toBe(true);
  });

  it("counts characters by Unicode code point at the length boundary", () => {
    expect(isCompliantPassword(`${"A".repeat(125)}a1😀`)).toBe(true);
    expect(isCompliantPassword(`${"A".repeat(126)}a1😀`)).toBe(false);
  });

  it.each([
    ["too short", "Ex1!"],
    ["missing uppercase", "example1!"],
    ["missing lowercase", "EXAMPLE1!"],
    ["missing digit", "Example!"],
    ["missing special character", "Example11"],
    ["using a Unicode letter where a symbol is required", "Mậtkhẩu1"],
    ["whitespace-only special character", "Example1 "],
    ["too long", `${"A".repeat(126)}a1!`],
  ])("rejects a password that is %s", (_label, value) => {
    expect(isCompliantPassword(value)).toBe(false);
  });

  it("returns the required field message for an empty password", () => {
    const schema = createNewPasswordSchema({
      passwordRequired: "Enter a password.",
      passwordWeak: "Use a stronger password.",
    });

    const result = schema.safeParse("");

    expect(result.success).toBe(false);
    expect(result.error?.issues[0]?.message).toBe("Enter a password.");
  });

  it("returns the weak password message for a non-compliant password", () => {
    const schema = createNewPasswordSchema({
      passwordRequired: "Enter a password.",
      passwordWeak: "Use a stronger password.",
    });

    const result = schema.safeParse("weak");

    expect(result.success).toBe(false);
    expect(result.error?.issues[0]?.message).toBe("Use a stronger password.");
  });
});
