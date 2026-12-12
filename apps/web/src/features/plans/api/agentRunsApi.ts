import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import { agentRunSchema, type AgentRun } from "./agentRunSchemas";

export interface StartAgentRunRequest {
  inputRevision: number;
  /** Language of the model-written rationales of this run. */
  language: SupportedLocale;
}

const runsPath = (sessionId: string) =>
  `/planning-sessions/${encodeURIComponent(sessionId)}/agent-runs`;

/**
 * Starts Agent Mode work on a session. A `202` admission and the `200` replay
 * of an accepted key both yield the run's snapshot. The caller owns the key
 * and reuses it, with the same request, only to retry the same start.
 */
export async function startAgentRun(
  client: HttpClient,
  sessionId: string,
  { inputRevision, language }: StartAgentRunRequest,
  {
    idempotencyKey,
    locale,
  }: { idempotencyKey: string; locale: SupportedLocale },
): Promise<AgentRun> {
  return agentRunSchema.parse(
    await client.request<unknown>(runsPath(sessionId), {
      method: "POST",
      auth: true,
      headers: { "Accept-Language": locale, "Idempotency-Key": idempotencyKey },
      body: { inputRevision, language },
    }),
  );
}

/** Reads the latest saved snapshot of a run. The read starts no work. */
export async function getAgentRun(
  client: HttpClient,
  sessionId: string,
  runId: string,
  { locale, signal }: { locale: SupportedLocale; signal: AbortSignal },
): Promise<AgentRun> {
  return agentRunSchema.parse(
    await client.request<unknown>(
      `${runsPath(sessionId)}/${encodeURIComponent(runId)}`,
      { auth: true, headers: { "Accept-Language": locale }, signal },
    ),
  );
}
