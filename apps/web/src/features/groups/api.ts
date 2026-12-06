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
const vndAmount = z.number().int().min(1000).max(1000000000).nullable();
const limits = z.strictObject({
  groupBudgetVnd: vndAmount,
  myCapVnd: vndAmount,
  effectiveCapVnd: vndAmount,
});
const myCapResult = z.strictObject({ limits });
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
  limits,
});
const tripParticipants = z.strictObject({
  eligibleParticipants: z
    .array(
      z.strictObject({
        memberId: z.uuid(),
        displayName: z.string().min(1),
        isOrganizer: z.boolean(),
        selectedByDefault: z.literal(true),
      }),
    )
    .max(20),
  unavailableMembers: z
    .array(
      z.strictObject({
        memberId: z.uuid(),
        displayName: z.string().min(1),
      }),
    )
    .max(20),
  limits,
});
const invitationPreview = z.strictObject({
  groupName: groupSummary.shape.name,
  memberCount: groupSummary.shape.memberCount,
});
const invitationStatus = z
  .strictObject({
    live: z.boolean(),
    expiresAt: z.iso.datetime().nullable(),
  })
  .refine((status) => status.live === (status.expiresAt !== null));
const issuedInvitation = z.strictObject({
  token: z.string().regex(/^[A-Za-z0-9_-]{16,128}$/),
  expiresAt: z.iso.datetime(),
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

async function updateGroup(
  client: HttpClient,
  groupId: string,
  body: { name: string } | { groupBudgetVnd: number },
) {
  return groupDetails.parse(
    await client.request<unknown>(`/groups/${encodeURIComponent(groupId)}`, {
      method: "PATCH",
      auth: true,
      body,
    }),
  );
}

export const renameGroup = (
  client: HttpClient,
  groupId: string,
  name: string,
) => updateGroup(client, groupId, { name });

export const setGroupBudget = (
  client: HttpClient,
  groupId: string,
  groupBudgetVnd: number,
) => updateGroup(client, groupId, { groupBudgetVnd });
export async function getTripParticipants(
  client: HttpClient,
  groupId: string,
  signal: AbortSignal,
) {
  return tripParticipants.parse(
    await client.request<unknown>(
      `/groups/${encodeURIComponent(groupId)}/trip-participants`,
      { auth: true, signal },
    ),
  );
}

export async function replaceMyCap(
  client: HttpClient,
  groupId: string,
  personalCapVnd: number | null,
) {
  return myCapResult.parse(
    await client.request<unknown>(
      `/groups/${encodeURIComponent(groupId)}/my-cap`,
      { method: "PUT", auth: true, body: { personalCapVnd } },
    ),
  );
}

export async function getInvitationStatus(
  client: HttpClient,
  groupId: string,
  signal: AbortSignal,
) {
  return invitationStatus.parse(
    await client.request<unknown>(
      `/groups/${encodeURIComponent(groupId)}/invitation`,
      { auth: true, signal },
    ),
  );
}

export async function issueInvitation(
  client: HttpClient,
  groupId: string,
  expiresInDays: 1 | 7 | 30,
) {
  return issuedInvitation.parse(
    await client.request<unknown>(
      `/groups/${encodeURIComponent(groupId)}/invitation`,
      { method: "POST", auth: true, body: { expiresInDays } },
    ),
  );
}

export async function revokeInvitation(client: HttpClient, groupId: string) {
  await client.request<void>(
    `/groups/${encodeURIComponent(groupId)}/invitation`,
    { method: "DELETE", auth: true },
  );
}

export async function previewInvitation(
  client: HttpClient,
  token: string,
  signal: AbortSignal,
) {
  return invitationPreview.parse(
    await client.request<unknown>("/group-invitations/preview", {
      method: "POST",
      auth: true,
      body: { token },
      signal,
    }),
  );
}

export async function acceptInvitation(client: HttpClient, token: string) {
  const { status, body } = await client.requestWithStatus<unknown>(
    "/group-invitations/acceptance",
    { method: "POST", auth: true, body: { token } },
  );
  if (status !== 200 && status !== 201) {
    throw new Error("Unexpected acceptance status");
  }
  return { alreadyMember: status === 200, group: groupDetails.parse(body) };
}
