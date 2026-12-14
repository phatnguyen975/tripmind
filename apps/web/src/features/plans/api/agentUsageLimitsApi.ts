import { z } from "zod";
import type { HttpClient } from "@/shared/api";

// The administrator limit page reads the fields it shows. Objects are not
// strict, so other fields of a real body never cause a rejection.
const scope = z.enum(["individual", "group"]);
const dailyLimit = z.number().int().min(0).max(100);
const revision = z.number().int().min(1);
const dateTime = z.iso.datetime({ offset: true });

export const agentUsageLimit = z.object({
  scope,
  dailyLimit,
  defaultLimit: z.literal([5, 10]),
  isDefault: z.boolean(),
  revision,
  lastChangedAt: dateTime.nullable(),
});

export const agentUsageLimitPair = z.object({
  individual: agentUsageLimit,
  group: agentUsageLimit,
});

const agentUsageLimitChange = z.object({
  changeId: z.uuid(),
  scope,
  previousLimit: dailyLimit,
  newLimit: dailyLimit,
  revision,
  changedAt: dateTime,
  changedBy: z.object({ displayName: z.string().min(1) }),
});

export const agentUsageLimitChangePage = z.object({
  items: z.array(agentUsageLimitChange).max(50),
  nextCursor: z.string().min(1).max(512).nullable(),
});

export type AgentUsageScope = z.infer<typeof scope>;
export type AgentUsageLimit = z.infer<typeof agentUsageLimit>;
export type AgentUsageLimitPair = z.infer<typeof agentUsageLimitPair>;
export type AgentUsageLimitChange = z.infer<typeof agentUsageLimitChange>;
export type AgentUsageLimitChangePage = z.infer<
  typeof agentUsageLimitChangePage
>;

/** Cache keys of one administrator's limit data. */
export const agentLimitKeys = {
  limits: (accountId: string | undefined) =>
    ["agent-usage-limits", accountId] as const,
  changes: (accountId: string | undefined) =>
    ["agent-usage-limit-changes", accountId] as const,
};

/** Page size of the change history: the step of **Show more**. */
const HISTORY_PAGE_SIZE = 5;

/** Reads both daily limits. */
export async function getAgentUsageLimits(
  client: HttpClient,
  signal: AbortSignal,
): Promise<AgentUsageLimitPair> {
  return agentUsageLimitPair.parse(
    await client.request<unknown>("/admin/agent-usage-limits", {
      auth: true,
      signal,
    }),
  );
}

/** Changes one limit, naming the revision the administrator last read. */
export async function changeAgentUsageLimit(
  client: HttpClient,
  target: AgentUsageScope,
  { dailyLimit, revision }: { dailyLimit: number; revision: number },
  signal: AbortSignal,
): Promise<AgentUsageLimit> {
  return agentUsageLimit.parse(
    await client.request<unknown>(`/admin/agent-usage-limits/${target}`, {
      method: "PUT",
      auth: true,
      body: { dailyLimit, revision },
      signal,
    }),
  );
}

export interface ListAgentUsageLimitChangesOptions {
  signal: AbortSignal;
  /** Omitted or `null` lists both scopes. */
  scope?: AgentUsageScope | null;
  cursor?: string | null;
}

/** Lists one page of limit changes, newest first. */
export async function listAgentUsageLimitChanges(
  client: HttpClient,
  { signal, scope = null, cursor = null }: ListAgentUsageLimitChangesOptions,
): Promise<AgentUsageLimitChangePage> {
  const params = new URLSearchParams({ limit: String(HISTORY_PAGE_SIZE) });
  if (scope !== null) params.set("scope", scope);
  if (cursor !== null) params.set("cursor", cursor);
  return agentUsageLimitChangePage.parse(
    await client.request<unknown>(
      `/admin/agent-usage-limit-changes?${params}`,
      {
        auth: true,
        signal,
      },
    ),
  );
}
