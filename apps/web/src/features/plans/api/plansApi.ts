import { z } from "zod";
import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import type { ReplaceDraftRequest } from "../model/draftEdits";
import {
  plannedPlaceSchema,
  planningSessionSchema,
  planningMode,
  type PlannedPlace,
  type PlanningSession,
} from "./planningSchemas";
import { listMyGroupNames } from "./schedulesApi";

// The plans feature reads only the fields its screens use. Objects are not
// strict, so other fields of a real body never cause a rejection. The full
// session schema lives in planningSchemas.ts.
const localDate = z.iso.date();

const session = z.object({
  sessionId: z.uuid(),
  state: z.enum(["open", "saved", "cancelled"]),
});

const sessionSummary = z.object({
  sessionId: z.uuid(),
  mode: planningMode,
  scope: z.enum(["individual", "group"]),
  group: z.object({ groupId: z.uuid(), name: z.string().min(1) }).nullable(),
  startDate: localDate,
  endDate: localDate,
  updatedAt: z.iso.datetime({ offset: true }),
});

const sessionPage = z.object({
  items: z.array(sessionSummary).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

const groupDetails = z.object({
  limits: z.object({ groupBudgetVnd: z.number().int().nullable() }),
});

const placePage = z.object({
  items: z.array(
    z.object({
      id: z.string().min(1),
      nameVi: z.string().min(1),
      nameEn: z.string().min(1).nullable(),
    }),
  ),
});

// The place picker also shows each match's district.
const pickerPlacePage = z.object({
  items: z.array(
    z.object({
      id: z.string().min(1),
      nameVi: z.string().min(1),
      nameEn: z.string().min(1).nullable(),
      district: z.string().min(1),
    }),
  ),
});

export type PlanningSessionRef = z.infer<typeof session>;
export type PlanningSessionSummary = z.infer<typeof sessionSummary>;
export type PlanningSessionPage = z.infer<typeof sessionPage>;
export type StartingPlace = z.infer<typeof placePage>["items"][number];
export type PickerPlace = z.infer<typeof pickerPlacePage>["items"][number];

export interface TripDay {
  date: string;
  opensAtMinute: number;
  closesAtMinute: number;
}

export type StartPlanningRequest = {
  /** Omitted for Manual Mode, the server's default. */
  mode?: "agent";
} & (
  | {
      scope: "individual";
      days: TripDay[];
      startingPlaceId: string;
      individualBudgetVnd: number;
    }
  | {
      scope: "group";
      groupId: string;
      days: TripDay[];
      startingPlaceId: string;
    }
);

/** Input changes of an open session: the revision and at least one field. */
export interface ChangeInputsRequest {
  inputRevision: number;
  days?: TripDay[];
  startingPlaceId?: string;
  individualBudgetVnd?: number;
  participantIds?: string[];
}

export type GroupBudget =
  { kind: "set"; vnd: number } | { kind: "none" } | { kind: "unknown" };

export interface PlanningGroup {
  groupId: string;
  name: string;
  budget: GroupBudget;
}

/** Page size of the open-session list; one page holds all 20 open drafts. */
export const SESSION_PAGE_SIZE = 50;
const PLACE_SUGGESTIONS = 10;
const PICKER_PLACES = 20;

export const plansQueryKeys = {
  all: (accountId: string) => ["plans", accountId] as const,
  sessions: (accountId: string) => ["plans", accountId, "sessions"] as const,
  groups: (accountId: string) => ["plans", accountId, "groups"] as const,
  // Rule messages follow the language, so each language is its own read.
  session: (accountId: string, sessionId: string, locale: SupportedLocale) =>
    ["plans", accountId, "session", sessionId, locale] as const,
  /** Every language's read of one session. */
  sessionReads: (accountId: string, sessionId: string) =>
    ["plans", accountId, "session", sessionId] as const,
  run: (
    accountId: string,
    sessionId: string,
    runId: string,
    locale: SupportedLocale,
  ) => ["plans", accountId, "run", sessionId, runId, locale] as const,
  // Counts and times only, so one read serves either interface language.
  allowance: (accountId: string, sessionId: string) =>
    ["plans", accountId, "allowance", sessionId] as const,
  // Rationales keep the run's language and place names carry both languages,
  // so one read serves either interface language.
  proposal: (accountId: string, sessionId: string, runId: string) =>
    ["plans", accountId, "proposal", sessionId, runId] as const,
  // Violation messages follow the language; each finished generation, at its
  // progress revision, is a new read.
  result: (
    accountId: string,
    sessionId: string,
    runId: string,
    locale: SupportedLocale,
    revision: number,
  ) =>
    ["plans", accountId, "result", sessionId, runId, locale, revision] as const,
  place: (placeId: string) => ["plans", "place", placeId] as const,
  placeSearch: (query: string, locale: SupportedLocale) =>
    ["plans", "placeSearch", locale, query] as const,
};

const sessionPath = (sessionId: string) =>
  `/planning-sessions/${encodeURIComponent(sessionId)}`;

export async function listPlanningSessions(
  client: HttpClient,
  signal: AbortSignal,
  cursor: string | null = null,
): Promise<PlanningSessionPage> {
  const params = new URLSearchParams({ limit: String(SESSION_PAGE_SIZE) });
  if (cursor !== null) params.set("cursor", cursor);
  return sessionPage.parse(
    await client.request<unknown>(`/planning-sessions?${params}`, {
      auth: true,
      signal,
    }),
  );
}

/**
 * Starts a session. Each success creates a new session that counts toward
 * the limit of 20, so a failed start is never resent automatically.
 */
export async function startPlanningSession(
  client: HttpClient,
  request: StartPlanningRequest,
  locale: SupportedLocale,
): Promise<PlanningSessionRef> {
  return session.parse(
    await client.request<unknown>("/planning-sessions", {
      method: "POST",
      auth: true,
      headers: { "Accept-Language": locale },
      body: request,
    }),
  );
}

export async function cancelPlanningSession(
  client: HttpClient,
  sessionId: string,
): Promise<PlanningSessionRef> {
  return session.parse(
    await client.request<unknown>(`${sessionPath(sessionId)}/cancellation`, {
      method: "POST",
      auth: true,
    }),
  );
}

/** Reads a session with its inputs, draft and a current evaluation. */
export async function getPlanningSession(
  client: HttpClient,
  sessionId: string,
  locale: SupportedLocale,
  signal: AbortSignal,
): Promise<PlanningSession> {
  return planningSessionSchema.parse(
    await client.request<unknown>(sessionPath(sessionId), {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

export async function changePlanningInputs(
  client: HttpClient,
  sessionId: string,
  request: ChangeInputsRequest,
  locale: SupportedLocale,
): Promise<PlanningSession> {
  return planningSessionSchema.parse(
    await client.request<unknown>(sessionPath(sessionId), {
      method: "PATCH",
      auth: true,
      headers: { "Accept-Language": locale },
      body: request,
    }),
  );
}

/** Stores the whole draft; the response session replaces the shown one. */
export async function replacePlanningDraft(
  client: HttpClient,
  sessionId: string,
  request: ReplaceDraftRequest,
  locale: SupportedLocale,
): Promise<PlanningSession> {
  return planningSessionSchema.parse(
    await client.request<unknown>(`${sessionPath(sessionId)}/draft`, {
      method: "PUT",
      auth: true,
      headers: { "Accept-Language": locale },
      body: request,
    }),
  );
}

/** Reads a place's options and typical duration. Place details are public. */
export async function getPlannedPlace(
  client: HttpClient,
  placeId: string,
  signal: AbortSignal,
): Promise<PlannedPlace> {
  return plannedPlaceSchema.parse(
    await client.request<unknown>(`/places/${encodeURIComponent(placeId)}`, {
      signal,
    }),
  );
}

async function readGroupBudget(
  client: HttpClient,
  groupId: string,
  signal: AbortSignal,
): Promise<GroupBudget> {
  try {
    const { limits } = groupDetails.parse(
      await client.request<unknown>(`/groups/${encodeURIComponent(groupId)}`, {
        auth: true,
        signal,
      }),
    );
    return limits.groupBudgetVnd === null
      ? { kind: "none" }
      : { kind: "set", vnd: limits.groupBudgetVnd };
  } catch (error) {
    if (signal.aborted) throw error;
    // The start request still decides whether the group has a budget.
    return { kind: "unknown" };
  }
}

/**
 * Reads every group of the requester with its current budget. The group
 * list carries no budget, so each group's details are read concurrently.
 */
export async function listMyGroupsWithBudgets(
  client: HttpClient,
  signal: AbortSignal,
): Promise<PlanningGroup[]> {
  const groups = await listMyGroupNames(client, signal);
  return Promise.all(
    groups.map(async ({ groupId, name }) => ({
      groupId,
      name,
      budget: await readGroupBudget(client, groupId, signal),
    })),
  );
}

/** Suggests checked places for the starting point. Place search is public. */
export async function searchStartingPlaces(
  client: HttpClient,
  query: string,
  locale: SupportedLocale,
  signal: AbortSignal,
): Promise<StartingPlace[]> {
  const params = new URLSearchParams({
    q: query.trim(),
    lang: locale,
    limit: String(PLACE_SUGGESTIONS),
  });
  const { items } = placePage.parse(
    await client.request<unknown>(`/places?${params}`, { signal }),
  );
  return items;
}

/**
 * Lists places for the place picker. A blank query browses the active
 * release by name. Place search is public.
 */
export async function searchPlannerPlaces(
  client: HttpClient,
  query: string,
  locale: SupportedLocale,
  signal: AbortSignal,
): Promise<PickerPlace[]> {
  const params = new URLSearchParams({
    q: query.trim(),
    lang: locale,
    limit: String(PICKER_PLACES),
  });
  const { items } = pickerPlacePage.parse(
    await client.request<unknown>(`/places?${params}`, { signal }),
  );
  return items;
}

/** The place name to show: English when available in English, else Vietnamese. */
export function startingPlaceName(
  place: Pick<StartingPlace, "nameVi" | "nameEn">,
  locale: SupportedLocale,
): string {
  return locale === "en" ? (place.nameEn ?? place.nameVi) : place.nameVi;
}
