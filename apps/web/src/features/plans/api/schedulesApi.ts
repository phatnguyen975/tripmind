import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import {
  groupNamePage,
  schedule,
  schedulePage,
  sharedScheduleEvaluation,
  type GroupName,
  type Schedule,
  type SchedulePage,
  type SharedScheduleEvaluation,
} from "./scheduleSchemas";

/** Page size of the Saved tab: the contract's default. */
export const SCHEDULE_PAGE_SIZE = 20;
const GROUP_PAGE_SIZE = 50;

export const schedulesQueryKeys = {
  all: (accountId: string) => ["schedules", accountId] as const,
  list: (accountId: string, locale: SupportedLocale, groupId: string | null) =>
    ["schedules", accountId, "list", locale, groupId] as const,
  one: (accountId: string, locale: SupportedLocale, scheduleId: string) =>
    ["schedules", accountId, "one", locale, scheduleId] as const,
  groupNames: (accountId: string) =>
    ["schedules", accountId, "group-names"] as const,
};

export interface ListSchedulesOptions {
  locale: SupportedLocale;
  signal: AbortSignal;
  cursor?: string | null;
  /** Sent unchanged: the server decides whether the value is valid. */
  groupId?: string | null;
}

/**
 * Lists the saved schedules the requester can read, newest first. The
 * server localizes warning messages by `Accept-Language`.
 */
export async function listMySchedules(
  client: HttpClient,
  { locale, signal, cursor = null, groupId = null }: ListSchedulesOptions,
): Promise<SchedulePage> {
  const params = new URLSearchParams({ limit: String(SCHEDULE_PAGE_SIZE) });
  if (groupId !== null) params.set("groupId", groupId);
  if (cursor !== null) params.set("cursor", cursor);
  return schedulePage.parse(
    await client.request<unknown>(`/schedules?${params}`, {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

/** Reads one saved schedule with its current budget status. */
export async function getSchedule(
  client: HttpClient,
  scheduleId: string,
  { locale, signal }: { locale: SupportedLocale; signal: AbortSignal },
): Promise<Schedule> {
  return schedule.parse(
    await client.request<unknown>(
      `/schedules/${encodeURIComponent(scheduleId)}`,
      { auth: true, headers: { "Accept-Language": locale }, signal },
    ),
  );
}

/**
 * Reads the names of every group of the requester, for the filter links.
 * The list is enough: no group's details are read.
 */
export async function listMyGroupNames(
  client: HttpClient,
  signal: AbortSignal,
): Promise<GroupName[]> {
  const groups: GroupName[] = [];
  let cursor: string | null = null;
  do {
    const params = new URLSearchParams({ limit: String(GROUP_PAGE_SIZE) });
    if (cursor !== null) params.set("cursor", cursor);
    const page: ReturnType<typeof groupNamePage.parse> = groupNamePage.parse(
      await client.request<unknown>(`/groups?${params}`, {
        auth: true,
        signal,
      }),
    );
    groups.push(...page.items);
    cursor = page.nextCursor;
  } while (cursor !== null);
  return groups;
}

/** The session revisions and estimate the creator reviewed. */
export interface SaveScheduleRequest {
  sessionId: string;
  inputRevision: number;
  draftRevision: number;
  estimateDigest: string;
}

/**
 * Saves a reviewed draft as a schedule. A `201` and the `200` replay of an
 * accepted key both yield the saved schedule. The caller owns the key and
 * reuses it only to retry the same submission.
 */
export async function saveSchedule(
  client: HttpClient,
  {
    sessionId,
    inputRevision,
    draftRevision,
    estimateDigest,
  }: SaveScheduleRequest,
  {
    idempotencyKey,
    locale,
  }: { idempotencyKey: string; locale: SupportedLocale },
): Promise<Schedule> {
  return schedule.parse(
    await client.request<unknown>("/schedules", {
      method: "POST",
      auth: true,
      headers: { "Accept-Language": locale, "Idempotency-Key": idempotencyKey },
      body: { sessionId, inputRevision, draftRevision, estimateDigest },
    }),
  );
}

export interface SharedScheduleEditStopPayload {
  stopId: string;
  placeId: string;
  startMinute: number;
  endMinute: number;
  selections: {
    participantId: string;
    options: { optionId: string; quantity: number }[];
  }[];
}

export interface SharedScheduleEditPayload {
  revision: number;
  itinerary: {
    date: string;
    stops: SharedScheduleEditStopPayload[];
  }[];
}

export interface UpdateSharedSchedulePayload extends SharedScheduleEditPayload {
  reviewDigest: string;
}

/** Evaluates a proposed update to a saved group schedule without saving it. */
export async function evaluateSharedScheduleEdit(
  client: HttpClient,
  scheduleId: string,
  payload: SharedScheduleEditPayload,
  { locale, signal }: { locale: SupportedLocale; signal?: AbortSignal },
): Promise<SharedScheduleEvaluation> {
  return sharedScheduleEvaluation.parse(
    await client.request<unknown>(
      `/schedules/${encodeURIComponent(scheduleId)}/evaluation`,
      {
        method: "POST",
        auth: true,
        headers: { "Accept-Language": locale },
        body: payload,
        signal,
      },
    ),
  );
}

/** Submits a reviewed shared schedule update for atomic acceptance. */
export async function updateSharedSchedule(
  client: HttpClient,
  scheduleId: string,
  payload: UpdateSharedSchedulePayload,
  { locale, signal }: { locale: SupportedLocale; signal?: AbortSignal },
): Promise<Schedule> {
  return schedule.parse(
    await client.request<unknown>(
      `/schedules/${encodeURIComponent(scheduleId)}`,
      {
        method: "PATCH",
        auth: true,
        headers: { "Accept-Language": locale },
        body: payload,
        signal,
      },
    ),
  );
}
