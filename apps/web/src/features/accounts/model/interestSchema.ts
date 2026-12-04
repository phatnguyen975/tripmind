import { z } from "zod";

export const MAX_INTEREST_TAGS = 20;
export const MAX_INTEREST_TAG_LENGTH = 64;

export const interestTagSchema = z
  .string()
  .trim()
  .min(1)
  .max(MAX_INTEREST_TAG_LENGTH)
  .regex(/\S/);

export const interestTagsSchema = z
  .array(interestTagSchema)
  .max(MAX_INTEREST_TAGS)
  .refine((tags) => new Set(tags).size === tags.length, {
    message: "Interest tags must be unique.",
  });

export const myInterestsResponseSchema = z
  .object({
    interestTags: interestTagsSchema,
  })
  .strict();

export type MyInterests = z.infer<typeof myInterestsResponseSchema>;

export type InterestTagError = "required" | "tooLong" | "duplicate" | "limit";

export type AddInterestTagResult =
  { tags: string[] } | { error: InterestTagError };

/**
 * Validates and appends one interest tag to the current draft. The input list
 * is never mutated so rejected input leaves the caller's work untouched.
 */
export function addInterestTag(
  existingTags: readonly string[],
  rawTag: string,
): AddInterestTagResult {
  const tag = rawTag.trim();
  if (!tag) return { error: "required" };
  if (tag.length > MAX_INTEREST_TAG_LENGTH) return { error: "tooLong" };
  if (existingTags.includes(tag)) return { error: "duplicate" };
  if (existingTags.length >= MAX_INTEREST_TAGS) return { error: "limit" };
  return { tags: [...existingTags, tag] };
}

export function areInterestTagsEqual(
  left: readonly string[],
  right: readonly string[],
) {
  return (
    left.length === right.length &&
    left.every((tag, index) => tag === right[index])
  );
}
