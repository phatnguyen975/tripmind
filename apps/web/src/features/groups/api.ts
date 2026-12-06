import { z } from "zod";
import type { HttpClient } from "@/shared/api";

const groupSummary = z.object({
  groupId: z.string().min(1),
  name: z.string().min(1),
  isOrganizer: z.boolean(),
  memberCount: z.number().int().min(1).max(20),
});
const groupPage = z.object({
  items: z.array(groupSummary).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export async function listGroups(client: HttpClient, signal: AbortSignal) {
  return groupPage.parse(
    await client.request<unknown>("/groups?limit=20", { auth: true, signal }),
  );
}
