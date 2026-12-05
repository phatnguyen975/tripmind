import { describe, expect, it } from "vitest";
import { placeMessages } from "./messages";

function keyPaths(value: unknown, prefix = ""): string[] {
  if (typeof value !== "object" || value === null) return [prefix];
  return Object.entries(value).flatMap(([key, child]) =>
    keyPaths(child, prefix ? `${prefix}.${key}` : key),
  );
}

describe("place messages (T05.1-D)", () => {
  it("define every label in both Vietnamese and English", () => {
    expect(keyPaths(placeMessages.en).sort()).toEqual(
      keyPaths(placeMessages.vi).sort(),
    );
  });

  it("have no empty label", () => {
    for (const locale of ["vi", "en"] as const) {
      const empty = keyPaths(placeMessages[locale]).filter((path) => {
        const value = path
          .split(".")
          .reduce<unknown>(
            (node, key) => (node as Record<string, unknown>)[key],
            placeMessages[locale],
          );
        return typeof value === "string" && value.trim() === "";
      });
      expect(empty).toEqual([]);
    }
  });
});
