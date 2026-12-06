import { z } from "zod";

export const myRatingSchema = z.object({
  stars: z.number().int().min(1).max(5),
  ratedAt: z.string().min(1),
});

export type MyRating = z.infer<typeof myRatingSchema>;

export const placeActivitySchema = z.object({
  placeId: z.string().min(1),
  available: z.boolean(),
  savedAt: z.string().min(1).nullable(),
  visitCount: z.number().int().min(0),
  lastCheckedInAt: z.string().min(1).nullable(),
  checkedInToday: z.boolean(),
  myRating: myRatingSchema.nullable(),
  canRate: z.boolean(),
});

export type PlaceActivity = z.infer<typeof placeActivitySchema>;

export const savedPlaceSchema = z.object({
  placeId: z.string().min(1),
  savedAt: z.string().min(1),
});

export type SavedPlace = z.infer<typeof savedPlaceSchema>;

export const checkInResultSchema = z.object({
  checkIn: z.object({
    checkedInAt: z.string().min(1),
    localDate: z.string().min(1),
  }),
  newVisit: z.boolean(),
  visitCount: z.number().int().min(0),
});

export type CheckInResult = z.infer<typeof checkInResultSchema>;
