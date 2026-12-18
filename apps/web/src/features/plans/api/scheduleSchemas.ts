import { z } from "zod";

// The Saved tab and the schedule page read the fields they show. Objects are
// not strict, so other fields of a real body never cause a rejection. A
// warning `code` is an open set: `message` is what the page shows.
const localDate = z.iso.date();
const dateTime = z.iso.datetime({ offset: true });
const cursor = z.string().min(1).max(512).nullable();

const groupRef = z.object({ groupId: z.uuid(), name: z.string().min(1) });

const budgetStatus = z.object({
  state: z.enum(["withinLimits", "overBudget"]),
  currentGroupBudgetVnd: z.number().int().nonnegative(),
  exceededLimits: z.array(z.enum(["groupBudget", "applicableCap"])),
  participantsOverCap: z.array(z.uuid()),
});

const placeRef = z.object({
  placeId: z.string().min(1),
  nameVi: z.string().min(1),
  nameEn: z.string().min(1).nullable(),
  indoorOutdoor: z.enum(["indoor", "outdoor"]),
  available: z.boolean(),
});

// Price fields are null for an option that the accepted release lacks.
const selectedOption = z.object({
  optionId: z.string().min(1),
  name: z.string().min(1),
  priceVnd: z.number().int().nonnegative().nullable(),
  visitChargeRelation: z
    .enum(["coversVisit", "addOn", "unresolved"])
    .nullable(),
  available: z.boolean(),
  quantity: z.number().int().positive().optional(),
});

const stop = z.object({
  stopId: z.uuid(),
  place: placeRef,
  startMinute: z.number().int().min(0).max(2879),
  endMinute: z.number().int().min(1).max(2880),
  selections: z.array(
    z.object({
      participantId: z.uuid(),
      options: z.array(selectedOption),
    }),
  ),
});

const warning = z.object({
  code: z.string().min(1),
  message: z.string().min(1),
  date: localDate,
  civilDate: localDate.nullable(),
  stopId: z.uuid().nullable(),
});

const scheduleSummary = z.object({
  scheduleId: z.uuid(),
  scope: z.enum(["individual", "group"]),
  group: groupRef.nullable(),
  startDate: localDate,
  endDate: localDate,
  creatorDisplayName: z.string().min(1),
  savedAt: dateTime,
  budgetStatus: budgetStatus.nullable(),
});

export const schedulePage = z.object({
  items: z.array(scheduleSummary).max(50),
  nextCursor: cursor,
});

export const schedule = z.object({
  scheduleId: z.uuid(),
  revision: z.number().int().positive().optional(),
  sharedEdit: z
    .object({
      revision: z.number().int().positive(),
      state: z.enum(["editable", "tripDatePast"]),
    })
    .optional(),
  mode: z.enum(["manual", "agent"]).optional(),
  scope: z.enum(["individual", "group"]),
  group: groupRef.nullable(),
  creatorDisplayName: z.string().min(1),
  savedAt: dateTime,
  release: z.object({ version: z.string().min(1) }),
  days: z.array(
    z.object({
      date: localDate,
      opensAtMinute: z.number().int(),
      closesAtMinute: z.number().int(),
    }),
  ),
  startingPlace: placeRef,
  participants: z.array(
    z.object({
      participantId: z.uuid(),
      displayName: z.string().min(1),
      estimateVnd: z.number().int().nonnegative(),
    }),
  ),
  itinerary: z.array(z.object({ date: localDate, stops: z.array(stop) })),
  totalVnd: z.number().int().nonnegative(),
  budgetAtAcceptanceVnd: z.number().int().nonnegative(),
  warnings: z.array(warning),
  budgetStatus: budgetStatus.nullable(),
});

export const groupNamePage = z.object({
  items: z.array(z.object({ groupId: z.uuid(), name: z.string().min(1) })),
  nextCursor: cursor,
});

export type BudgetStatus = z.infer<typeof budgetStatus>;
export type ScheduleSummary = z.infer<typeof scheduleSummary>;
export type SchedulePage = z.infer<typeof schedulePage>;

const evaluationParticipant = z.object({
  participantId: z.uuid(),
  displayName: z.string().min(1),
  estimateVnd: z.number().int().nonnegative().nullable(),
  complete: z.boolean(),
  exceedsApplicableCap: z.boolean(),
});

const evaluationStopCost = z.object({
  participantId: z.uuid(),
  visitChargeVnd: z.number().int().nonnegative().nullable(),
  addOnsVnd: z.number().int().nonnegative().nullable(),
  totalVnd: z.number().int().nonnegative().nullable(),
});

const evaluationStop = z.object({
  stopId: z.uuid(),
  costs: z.array(evaluationStopCost),
});

const evaluationViolation = z.object({
  code: z.string().min(1),
  message: z.string().min(1),
  date: localDate.nullable().optional(),
  stopId: z.uuid().nullable().optional(),
});

export const sharedScheduleEvaluation = z.object({
  revision: z.number().int().positive(),
  evaluatedAt: dateTime,
  release: z.object({ version: z.string().min(1) }),
  currentGroupBudgetVnd: z.number().int().nonnegative(),
  participants: z.array(evaluationParticipant),
  stops: z.array(evaluationStop),
  totalVnd: z.number().int().nonnegative().nullable(),
  violations: z.array(evaluationViolation),
  warnings: z.array(warning),
  reviewDigest: z.string().min(1).nullable(),
});

export type SharedScheduleEvaluation = z.infer<typeof sharedScheduleEvaluation>;
export type SharedScheduleViolation = z.infer<typeof evaluationViolation>;
export type SharedScheduleWarning = z.infer<typeof warning>;
export type SchedulePlace = z.infer<typeof placeRef>;
export type ScheduleStop = z.infer<typeof stop>;
export type ScheduleWarning = z.infer<typeof warning>;
export type Schedule = z.infer<typeof schedule>;
export type GroupName = z.infer<typeof groupNamePage>["items"][number];
