import { describe, expect, it } from "vitest";
import {
  addInterestTag,
  interestTagsSchema,
  myInterestsResponseSchema,
} from "./interestSchema";

describe("interest contract schemas", () => {
  it("accepts an empty list and valid ordered tags", () => {
    expect(interestTagsSchema.parse([])).toEqual([]);
    expect(interestTagsSchema.parse(["architecture", "street food"])).toEqual([
      "architecture",
      "street food",
    ]);
    expect(myInterestsResponseSchema.parse({ interestTags: [] })).toEqual({
      interestTags: [],
    });
  });

  it("rejects blank, overlong, duplicate and over-limit tags", () => {
    expect(interestTagsSchema.safeParse([""]).success).toBe(false);
    expect(interestTagsSchema.safeParse(["   "]).success).toBe(false);
    expect(interestTagsSchema.safeParse(["x".repeat(65)]).success).toBe(false);
    expect(
      interestTagsSchema.safeParse(["architecture", "architecture"]).success,
    ).toBe(false);
    expect(
      interestTagsSchema.safeParse(
        Array.from({ length: 21 }, (_, index) => `tag-${index}`),
      ).success,
    ).toBe(false);
  });

  it("rejects malformed response shapes", () => {
    expect(myInterestsResponseSchema.safeParse({}).success).toBe(false);
    expect(
      myInterestsResponseSchema.safeParse({ interestTags: "architecture" })
        .success,
    ).toBe(false);
    expect(
      myInterestsResponseSchema.safeParse({
        interestTags: ["architecture"],
        extra: true,
      }).success,
    ).toBe(false);
  });

  it("preserves stored tag whitespace and only rejects exact duplicates", () => {
    expect(interestTagsSchema.parse([" architecture "])).toEqual([
      " architecture ",
    ]);
    expect(
      interestTagsSchema.safeParse(["architecture", " architecture "]).success,
    ).toBe(true);
  });
});

describe("addInterestTag", () => {
  it("trims and appends a valid tag without mutating the input", () => {
    const tags = ["architecture"];
    expect(addInterestTag(tags, "  street food  ")).toEqual({
      tags: ["architecture", "street food"],
    });
    expect(tags).toEqual(["architecture"]);
  });

  it("reports blank, overlong, duplicate and over-limit input", () => {
    expect(addInterestTag([], "   ")).toEqual({ error: "required" });
    expect(addInterestTag([], "x".repeat(65))).toEqual({ error: "tooLong" });
    expect(addInterestTag(["architecture"], " architecture ")).toEqual({
      error: "duplicate",
    });

    const full = Array.from({ length: 20 }, (_, index) => `tag-${index}`);
    expect(addInterestTag(full, "architecture")).toEqual({ error: "limit" });
    expect(full).toHaveLength(20);
  });
});
