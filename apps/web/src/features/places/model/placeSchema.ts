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

const OPENS_PATTERN = /^([01][0-9]|2[0-3]):[0-5][0-9]$/;
const CLOSES_PATTERN = /^(([0-3][0-9]|4[0-7]):[0-5][0-9]|48:00)$/;
const MAX_PERIODS_PER_DAY = 8;
const MAX_IMAGES = 20;
const MAX_PRICED_OPTIONS = 200;
const MAX_SOURCES = 20;

export const openingPeriodSchema = z.strictObject({
  opens: z.string().regex(OPENS_PATTERN),
  closes: z.string().regex(CLOSES_PATTERN),
});

const weekdayPeriodsSchema = z
  .array(openingPeriodSchema)
  .max(MAX_PERIODS_PER_DAY);

export const weeklyHoursSchema = z.strictObject({
  mon: weekdayPeriodsSchema,
  tue: weekdayPeriodsSchema,
  wed: weekdayPeriodsSchema,
  thu: weekdayPeriodsSchema,
  fri: weekdayPeriodsSchema,
  sat: weekdayPeriodsSchema,
  sun: weekdayPeriodsSchema,
});

export const pricedOptionSchema = z.strictObject({
  id: z.string().min(1),
  name: z.string().min(1),
  kind: z.enum(["ticket", "food", "drink", "service"]),
  priceVnd: z.number().int().min(0),
  visitChargeRelation: z.enum(["coversVisit", "addOn", "unresolved"]),
});

/** `covers` keeps topics the client does not know: the contract tells it to ignore them. */
export const placeSourceSchema = z.strictObject({
  url: z.url(),
  covers: z
    .array(z.string().min(1))
    .min(1)
    .refine((topics) => new Set(topics).size === topics.length),
});

export const placeLocationSchema = z.strictObject({
  latitude: z.number().min(-90).max(90),
  longitude: z.number().min(-180).max(180),
  precision: z.enum(["poi", "street"]),
});

export const placeDetailsSchema = z.strictObject({
  release: releaseSchema,
  id: z.string().regex(PLACE_ID_PATTERN),
  nameVi: z.string().min(1),
  nameEn: z.string().min(1).nullable(),
  type: placeTypeSchema,
  district: z.string().min(1),
  address: z.string().min(1),
  description: z.string().min(1),
  location: placeLocationSchema,
  weeklyHours: weeklyHoursSchema,
  openingHoursNote: z.string().nullable(),
  listedVisitPriceVnd: z.number().int().min(0),
  priceLevel: priceLevelSchema,
  typicalDurationMin: z.number().int().min(1).optional(),
  images: z.array(placeImageSchema).max(MAX_IMAGES),
  pricedOptions: z.array(pricedOptionSchema).max(MAX_PRICED_OPTIONS),
  sources: z.array(placeSourceSchema).min(1).max(MAX_SOURCES),
  checkedOn: z.iso.date(),
});

export type PlaceDetails = z.infer<typeof placeDetailsSchema>;
export type OpeningPeriod = z.infer<typeof openingPeriodSchema>;
export type PricedOption = z.infer<typeof pricedOptionSchema>;
export type PlaceLocation = z.infer<typeof placeLocationSchema>;

export type PlaceImage = z.infer<typeof placeImageSchema>;
export type PlaceType = z.infer<typeof placeTypeSchema>;
export type PlaceSummary = z.infer<typeof placeSummarySchema>;
export type SearchPlacesResponse = z.infer<typeof searchPlacesResponseSchema>;
export type PlaceFilterOptions = z.infer<typeof placeFilterOptionsSchema>;
