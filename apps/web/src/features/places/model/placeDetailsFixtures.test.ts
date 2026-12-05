import { describe, expect, it } from "vitest";
import fixtureJson from "../../../../tests/e2e/fixtures/hcm-r1-place-details.json";
import { placeDetailsSchema } from "./placeSchema";

// The browser suite serves these details. They must match the contract the
// client enforces, or the suite would pass on responses the product rejects.
const fixture: { release: string; items: Record<string, unknown> } =
  fixtureJson;

describe("browser suite place details (T05.6-A)", () => {
  it("covers exactly the places the suite opens", () => {
    expect(Object.keys(fixture.items).sort()).toEqual([
      "p002",
      "p019",
      "p054",
      "p109",
      "p900",
      "p901",
    ]);
  });

  it.each(Object.entries(fixture.items))(
    "serves %s in the strict details contract",
    (id, details) => {
      const parsed = placeDetailsSchema.safeParse(details);

      expect(parsed.error?.issues ?? []).toEqual([]);
      expect(parsed.data?.id).toBe(id);
      expect(parsed.data?.release.version).toBe(fixture.release);
    },
  );
});
