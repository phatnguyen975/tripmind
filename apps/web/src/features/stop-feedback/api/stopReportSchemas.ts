import { z } from "zod";

// Objects are not strict, so a field added to a real body never causes a
// rejection, and nothing the contract does not name is kept.
export const reportReason = z.enum([
  "closed",
  "wrong_price",
  "too_far",
  "poor_fit",
]);

export const revision = z.number().int().positive();

// The place as the reported revision recorded it.
const place = z.object({
  placeId: z.string().min(1),
  nameVi: z.string().min(1),
  nameEn: z.string().min(1).nullable(),
  indoorOutdoor: z.enum(["indoor", "outdoor"]),
  available: z.boolean(),
});

export const stopReportStop = z.object({
  stopId: z.uuid(),
  dayDate: z.iso.date(),
  startMinute: z.number().int().min(0).max(2879),
  endMinute: z.number().int().min(1).max(2880),
  place,
});

export const planningMode = z.enum(["manual", "agent"]);
export const tripScope = z.enum(["individual", "group"]);
export const groupRef = z.object({
  groupId: z.uuid(),
  name: z.string().min(1),
});

export const travelerStopReport = z.object({
  reportId: z.uuid(),
  scheduleId: z.uuid(),
  revision,
  isCurrentRevision: z.boolean(),
  mode: planningMode,
  scope: tripScope,
  group: groupRef.nullable(),
  stop: stopReportStop,
  reason: reportReason,
  reporter: z.object({
    memberId: z.uuid(),
    displayName: z.string().min(1),
  }),
  isOwnReport: z.boolean(),
  reportedAt: z.iso.datetime({ offset: true }),
});

/** One cursor page of stop reports, whoever reads them. */
export const reportPage = <Item extends z.ZodType>(item: Item) =>
  z.object({
    items: z.array(item).max(50),
    nextCursor: z.string().min(1).max(512).nullable(),
  });

export const stopReportPage = reportPage(travelerStopReport);

export type ReportReason = z.infer<typeof reportReason>;
export type PlanningMode = z.infer<typeof planningMode>;
export type TravelerStopReport = z.infer<typeof travelerStopReport>;
export type StopReportPage = z.infer<typeof stopReportPage>;
