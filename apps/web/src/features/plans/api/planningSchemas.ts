import { z } from "zod";

// Wire shapes of a planning session, owned by the planner. Objects are not
// strict, so fields a later contract revision adds never cause a rejection.
// Violation and warning codes are an open set and stay plain strings.
export const localDate = z.iso.date();
const instant = z.iso.datetime({ offset: true });
export const revision = z.number().int().min(1);
const memberId = z.uuid();
const minute = z.number().int().min(0);

export const placeRef = z.object({
  placeId: z.string().min(1),
  nameVi: z.string().min(1),
  nameEn: z.string().min(1).nullable(),
  indoorOutdoor: z.enum(["indoor", "outdoor"]),
  available: z.boolean(),
});

const selectedOption = z.object({
  optionId: z.string().min(1),
  name: z.string().min(1),
  // Omission means one unit; Agent Mode responses always include it.
  quantity: z.number().int().min(1).default(1),
  priceVnd: z.number().int().min(0).nullable(),
  visitChargeRelation: z
    .enum(["coversVisit", "addOn", "unresolved"])
    .nullable(),
  available: z.boolean(),
});

const stop = z.object({
  stopId: z.uuid(),
  place: placeRef,
  startMinute: minute,
  endMinute: minute,
  selections: z.array(
    z.object({ participantId: memberId, options: z.array(selectedOption) }),
  ),
});

export const draftSchema = z.object({
  draftRevision: revision,
  itinerary: z.array(z.object({ date: localDate, stops: z.array(stop) })),
});

export const planningMode = z.enum(["manual", "agent"]);

const tripDay = z.object({
  date: localDate,
  opensAtMinute: minute,
  closesAtMinute: minute,
});

const tripInputs = z.object({
  scope: z.enum(["individual", "group"]),
  group: z.object({ groupId: z.uuid(), name: z.string().min(1) }).nullable(),
  days: z.array(tripDay).min(1),
  startingPlace: placeRef,
  individualBudgetVnd: z.number().int().nullable(),
  participants: z
    .array(
      z.object({
        participantId: memberId,
        displayName: z.string().min(1),
        isCreator: z.boolean(),
      }),
    )
    .min(1),
});

const participantChoices = z.object({
  eligibleMembers: z.array(
    z.object({
      memberId,
      displayName: z.string().min(1),
      isOrganizer: z.boolean(),
    }),
  ),
  unavailableMembers: z.array(
    z.object({ memberId, displayName: z.string().min(1) }),
  ),
});

export const violationSchema = z.object({
  code: z.string().min(1),
  message: z.string().min(1),
  date: localDate.nullish(),
  civilDate: localDate.nullish(),
  stopId: z.uuid().nullish(),
  participantId: memberId.nullish(),
  optionId: z.string().min(1).nullish(),
});

const warning = z.object({
  code: z.string().min(1),
  message: z.string().min(1),
  date: localDate,
  civilDate: localDate.nullable(),
  stopId: z.uuid().nullable(),
});

export const evaluationSchema = z.object({
  evaluatedAt: instant,
  release: z.object({ version: z.string().min(1) }),
  inputRevision: revision,
  draftRevision: revision,
  budget: z.object({
    kind: z.enum(["individual", "group"]),
    amountVnd: z.number().int(),
  }),
  participants: z.array(
    z.object({
      participantId: memberId,
      displayName: z.string().min(1),
      estimateVnd: z.number().int().min(0),
      complete: z.boolean(),
      exceedsApplicableCap: z.boolean(),
    }),
  ),
  stops: z.array(
    z.object({
      stopId: z.uuid(),
      costs: z.array(
        z.object({
          participantId: memberId,
          visitChargeVnd: z.number().int().min(0).nullable(),
          addOnsVnd: z.number().int().min(0),
          totalVnd: z.number().int().min(0).nullable(),
        }),
      ),
    }),
  ),
  totalVnd: z.number().int().min(0),
  violations: z.array(violationSchema),
  warnings: z.array(warning),
  saveable: z.boolean(),
  estimateDigest: z.string().min(1),
});

export const planningSessionSchema = z.object({
  sessionId: z.uuid(),
  mode: planningMode,
  state: z.enum(["open", "saved", "cancelled"]),
  scheduleId: z.uuid().nullable(),
  createdAt: instant,
  updatedAt: instant,
  inputRevision: revision,
  inputs: tripInputs,
  participantChoices: participantChoices.nullable(),
  draft: draftSchema,
  evaluationStatus: z.enum(["available", "unavailable", "closed"]),
  evaluation: evaluationSchema.nullable(),
  // Agent Mode only: the run to resume, and the run behind the draft.
  currentRunId: z.uuid().nullish(),
  draftRunId: z.uuid().nullish(),
});

/** The place facts the planner needs: names, default duration and options. */
export const plannedPlaceSchema = z.object({
  id: z.string().min(1),
  nameVi: z.string().min(1),
  nameEn: z.string().min(1).nullable(),
  // Servers released before this field omit it; a new stop then lasts 60
  // minutes.
  typicalDurationMin: z.number().int().min(1).default(60),
  pricedOptions: z.array(
    z.object({
      id: z.string().min(1),
      name: z.string().min(1),
      priceVnd: z.number().int().min(0),
      visitChargeRelation: z.enum(["coversVisit", "addOn", "unresolved"]),
    }),
  ),
});

export type PlanningMode = z.infer<typeof planningMode>;
export type PlanningSession = z.infer<typeof planningSessionSchema>;
export type PlanningDraft = z.infer<typeof draftSchema>;
export type DraftStop = PlanningDraft["itinerary"][number]["stops"][number];
export type TripInputs = PlanningSession["inputs"];
export type TripWindow = TripInputs["days"][number];
export type ParticipantChoices = z.infer<typeof participantChoices>;
export type PlanningEvaluation = z.infer<typeof evaluationSchema>;
export type PlanningViolation = z.infer<typeof violationSchema>;
export type PlanningWarning = z.infer<typeof warning>;
export type PlannedPlace = z.infer<typeof plannedPlaceSchema>;
