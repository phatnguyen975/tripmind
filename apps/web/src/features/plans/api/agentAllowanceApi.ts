import { z } from "zod";
import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";

// The daily Agent Mode allowance a session's new runs draw on (FEAT-008).
// Objects are not strict, so other fields of a real body never cause a
// rejection.
export const agentAllowance = z.object({
  scope: z.enum(["individual", "group"]),
  status: z.enum(["available", "exhausted", "disabled"]),
  dailyLimit: z.number().int().min(0).max(100),
  used: z.number().int().min(0),
  remaining: z.number().int().min(0).max(100),
  accountingDate: z.iso.date(),
  resetAt: z.iso.datetime({ offset: true }),
});

export type AgentAllowance = z.infer<typeof agentAllowance>;

/**
 * Reads the allowance that applies to new runs from one session. The read is
 * informational and changes nothing; only a start admits a run.
 */
export async function getAgentAllowance(
  client: HttpClient,
  sessionId: string,
  { locale, signal }: { locale: SupportedLocale; signal: AbortSignal },
): Promise<AgentAllowance> {
  return agentAllowance.parse(
    await client.request<unknown>(
      `/planning-sessions/${encodeURIComponent(sessionId)}/agent-allowance`,
      { auth: true, headers: { "Accept-Language": locale }, signal },
    ),
  );
}
