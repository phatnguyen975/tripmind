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
  id: z.string().min(1).optional(),
  placeId: z.string().min(1).optional(),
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

export const savedPlaceItemSchema = z.object({
  id: z.string().min(1),
  nameVi: z.string().min(1),
  nameEn: z.string().min(1).nullable(),
  type: z.object({
    code: z.string().min(1),
    labelVi: z.string().min(1),
  }),
  district: z.string().min(1),
  primaryImage: z
    .object({
      url: z.string().min(1),
      attribution: z.string().nullable().optional(),
      sourceUrl: z.string().nullable().optional(),
    })
    .nullable(),
  savedAt: z.string().min(1),
  available: z.boolean(),
});

export type SavedPlaceItem = z.infer<typeof savedPlaceItemSchema>;

export const savedPlacesPageSchema = z.object({
  items: z.array(savedPlaceItemSchema),
  nextCursor: z.string().min(1).nullable(),
});

export type SavedPlacesPage = z.infer<typeof savedPlacesPageSchema>;

export const visitedPlaceItemSchema = z.object({
  id: z.string().min(1),
  nameVi: z.string().min(1),
  nameEn: z.string().min(1).nullable(),
  location: z.object({
    latitude: z.number(),
    longitude: z.number(),
    precision: z.enum(["poi", "street"]),
  }),
  visitCount: z.number().int().min(1),
  lastCheckedInAt: z.string().min(1),
  myRating: myRatingSchema.nullable(),
  available: z.boolean(),
});

export type VisitedPlaceItem = z.infer<typeof visitedPlaceItemSchema>;

export const visitedPlacesPageSchema = z.object({
  items: z.array(visitedPlaceItemSchema),
  nextCursor: z.string().min(1).nullable(),
});

export type VisitedPlacesPage = z.infer<typeof visitedPlacesPageSchema>;
