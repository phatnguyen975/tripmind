import { z } from "zod";
import type { HttpClient } from "@/shared/api";

const groupSummary = z.strictObject({
  groupId: z.uuid(),
  name: z
    .string()
    .min(1)
    .refine((name) => Array.from(name).length <= 60),
  isOrganizer: z.boolean(),
  memberCount: z.number().int().min(1).max(20),
});
const groupPage = z.strictObject({
  items: z.array(groupSummary).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});
const groupDetails = groupSummary.extend({
  members: z
    .array(
      z.strictObject({
        memberId: z.uuid(),
        displayName: z.string().min(1),
        isOrganizer: z.boolean(),
        availableForTrips: z.boolean(),
      }),
    )
    .min(1)
    .max(20),
  limits: z.strictObject({
    groupBudgetVnd: z.number().int().min(1000).max(1000000000).nullable(),
    myCapVnd: z.number().int().min(1000).max(1000000000).nullable(),
    effectiveCapVnd: z.number().int().min(1000).max(1000000000).nullable(),
  }),
});

export async function listGroups(
  client: HttpClient,
  signal: AbortSignal,
  cursor: string | null = null,
) {
  const params = new URLSearchParams({ limit: "20" });
  if (cursor !== null) params.set("cursor", cursor);
  return groupPage.parse(
    await client.request<unknown>(`/groups?${params}`, { auth: true, signal }),
  );
}

export async function getGroup(
  client: HttpClient,
  groupId: string,
  signal: AbortSignal,
) {
  return groupDetails.parse(
    await client.request<unknown>(`/groups/${encodeURIComponent(groupId)}`, {
      auth: true,
      signal,
    }),
  );
}

export async function createGroup(client: HttpClient, name: string) {
  return groupDetails.parse(
    await client.request<unknown>("/groups", {
      method: "POST",
      auth: true,
      body: { name },
    }),
  );
}

export async function renameGroup(
  client: HttpClient,
  groupId: string,
  name: string,
) {
  return groupDetails.parse(
    await client.request<unknown>(`/groups/${encodeURIComponent(groupId)}`, {
      method: "PATCH",
      auth: true,
      body: { name },
    }),
  );
}
