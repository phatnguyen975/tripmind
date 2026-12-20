import { describe, expect, it } from "vitest";
import { matchingMessages } from "./messages";

function collectKeys(obj: Record<string, unknown>, prefix = ""): string[] {
  const keys: string[] = [];
  for (const [key, value] of Object.entries(obj)) {
    const path = prefix ? `${prefix}.${key}` : key;
    if (value && typeof value === "object" && !Array.isArray(value)) {
      keys.push(...collectKeys(value as Record<string, unknown>, path));
    } else {
      keys.push(path);
    }
  }
  return keys.sort();
}

describe("matchingMessages", () => {
  it("keeps complete key parity between Vietnamese and English", () => {
    const viKeys = collectKeys(
      matchingMessages.vi as unknown as Record<string, unknown>,
    );
    const enKeys = collectKeys(
      matchingMessages.en as unknown as Record<string, unknown>,
    );
    expect(viKeys).toEqual(enKeys);
  });
});
