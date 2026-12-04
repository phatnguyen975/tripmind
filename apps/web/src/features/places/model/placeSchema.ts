import { z } from "zod";

const PLACE_ID_PATTERN = /^[a-z0-9][a-z0-9_-]{0,31}$/;
const PLACE_TYPE_CODE_PATTERN = /^[a-z][a-z0-9_]{0,63}$/;
const MAX_ITEMS_PER_PAGE = 50;
const MAX_CURSOR_LENGTH = 512;
const MAX_FILTER_VALUES = 50;

export const priceLevelSchema = z.number().int().min(1).max(4);

export const releaseSchema = z.strictObject({
  version: z.string().min(1),
});

export const placeTypeSchema = z.strictObject({
  code: z.string().regex(PLACE_TYPE_CODE_PATTERN),
  labelVi: z.string().min(1),
});

export const placeImageSchema = z.strictObject({
  url: z.url(),
  author: z.string().min(1),
  license: z.string().min(1),
  licenseUrl: z.url().nullable(),
  sourcePageUrl: z.url(),
});

export const placeSummarySchema = z.strictObject({
  id: z.string().regex(PLACE_ID_PATTERN),
  nameVi: z.string().min(1),
  nameEn: z.string().min(1).nullable(),
  type: placeTypeSchema,
  district: z.string().min(1),
  priceLevel: priceLevelSchema,
  primaryImage: placeImageSchema.nullable(),
});

export const searchPlacesResponseSchema = z.strictObject({
  release: releaseSchema,
  items: z.array(placeSummarySchema).max(MAX_ITEMS_PER_PAGE),
  nextCursor: z.string().max(MAX_CURSOR_LENGTH).nullable(),
});

export const placeFilterOptionsSchema = z.strictObject({
  release: releaseSchema,
  types: z.array(placeTypeSchema).max(MAX_FILTER_VALUES),
  districts: z.array(z.string().min(1)).max(MAX_FILTER_VALUES),
  priceLevels: z.tuple([
    z.literal(1),
    z.literal(2),
    z.literal(3),
    z.literal(4),
  ]),
});

export type PlaceImage = z.infer<typeof placeImageSchema>;
export type PlaceType = z.infer<typeof placeTypeSchema>;
export type PlaceSummary = z.infer<typeof placeSummarySchema>;
export type SearchPlacesResponse = z.infer<typeof searchPlacesResponseSchema>;
export type PlaceFilterOptions = z.infer<typeof placeFilterOptionsSchema>;
