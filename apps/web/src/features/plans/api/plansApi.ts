import { z } from "zod";
import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";

// The plans feature reads only the fields its screens use. Objects are not
// strict, so other fields of a real body never cause a rejection; the
// planner owns the full session schema.
const localDate = z.iso.date();

const session = z.object({
  sessionId: z.uuid(),
  state: z.enum(["open", "saved", "cancelled"]),
});

const sessionSummary = z.object({
  sessionId: z.uuid(),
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

const groupPage = z.object({
  items: z.array(z.object({ groupId: z.uuid(), name: z.string().min(1) })),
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

export type PlanningSessionRef = z.infer<typeof session>;
export type PlanningSessionSummary = z.infer<typeof sessionSummary>;
export type PlanningSessionPage = z.infer<typeof sessionPage>;
export type StartingPlace = z.infer<typeof placePage>["items"][number];

export interface TripDay {
  date: string;
  opensAtMinute: number;
  closesAtMinute: number;
}

export type StartPlanningRequest =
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
    };

export type GroupBudget =
  { kind: "set"; vnd: number } | { kind: "none" } | { kind: "unknown" };

export interface PlanningGroup {
  groupId: string;
  name: string;
  budget: GroupBudget;
}

/** Page size of the open-session list; one page holds all 20 open drafts. */
export const SESSION_PAGE_SIZE = 50;
const GROUP_PAGE_SIZE = 50;
const PLACE_SUGGESTIONS = 10;

export const plansQueryKeys = {
  all: (accountId: string) => ["plans", accountId] as const,
  sessions: (accountId: string) => ["plans", accountId, "sessions"] as const,
  groups: (accountId: string) => ["plans", accountId, "groups"] as const,
};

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
    await client.request<unknown>(
      `/planning-sessions/${encodeURIComponent(sessionId)}/cancellation`,
      { method: "POST", auth: true },
    ),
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
  const groups: { groupId: string; name: string }[] = [];
  let cursor: string | null = null;
  do {
    const params = new URLSearchParams({ limit: String(GROUP_PAGE_SIZE) });
    if (cursor !== null) params.set("cursor", cursor);
    const page: z.infer<typeof groupPage> = groupPage.parse(
      await client.request<unknown>(`/groups?${params}`, {
        auth: true,
        signal,
      }),
    );
    groups.push(...page.items);
    cursor = page.nextCursor;
  } while (cursor !== null);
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

/** The place name to show: English when available in English, else Vietnamese. */
export function startingPlaceName(
  place: Pick<StartingPlace, "nameVi" | "nameEn">,
  locale: SupportedLocale,
): string {
  return locale === "en" ? (place.nameEn ?? place.nameVi) : place.nameVi;
}
