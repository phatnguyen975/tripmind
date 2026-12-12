import { describe, expect, it } from "vitest";
import { chooseSelection } from "./selectionChoice";

const sets = { pinnedPlaceIds: ["p001"], removedPlaceIds: ["p002"] };

describe("chooseSelection", () => {
  it.each([
    ["pin", "p003", ["p001", "p003"], ["p002"]],
    ["unpin", "p001", [], ["p002"]],
    // The sets stay disjoint: a removed place is no longer pinned.
    ["remove", "p001", [], ["p002", "p001"]],
    ["restore", "p002", ["p001"], []],
  ] as const)("applies %s to %s", (choice, placeId, pinned, removed) => {
    expect(chooseSelection(sets, choice, placeId)).toEqual({
      pinnedPlaceIds: pinned,
      removedPlaceIds: removed,
    });
  });
});
