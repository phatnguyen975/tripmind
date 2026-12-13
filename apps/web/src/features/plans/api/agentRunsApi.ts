import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import {
  agentProposalSchema,
  agentResultSchema,
  agentRunSchema,
  agentSelectionSchema,
  type AgentProposal,
  type AgentResult,
  type AgentRun,
  type AgentSelection,
} from "./agentRunSchemas";
import { planningSessionSchema, type PlanningSession } from "./planningSchemas";

export interface StartAgentRunRequest {
  inputRevision: number;
  /** Language of the model-written rationales of this run. */
  language: SupportedLocale;
}

export interface ReplaceAgentSelectionRequest {
  selectionRevision: number;
  /** The complete sets; an empty one clears it. */
  pinnedPlaceIds: string[];
  removedPlaceIds: string[];
}

export interface AdoptAgentResultRequest {
  inputRevision: number;
  draftRevision: number;
  /** The revision of the result that the creator reviewed. */
  resultRevision: number;
}

const runsPath = (sessionId: string) =>
  `/planning-sessions/${encodeURIComponent(sessionId)}/agent-runs`;

export const runPath = (sessionId: string, runId: string) =>
  `${runsPath(sessionId)}/${encodeURIComponent(runId)}`;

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
    await client.request<unknown>(runPath(sessionId, runId), {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

/** Reads the checked candidates of a run and the saved selection. */
export async function getAgentProposal(
  client: HttpClient,
  sessionId: string,
  runId: string,
  { locale, signal }: { locale: SupportedLocale; signal: AbortSignal },
): Promise<AgentProposal> {
  return agentProposalSchema.parse(
    await client.request<unknown>(`${runPath(sessionId, runId)}/proposal`, {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

/** Saves the whole pinned and removed sets over the reviewed revision. */
export async function replaceAgentSelection(
  client: HttpClient,
  sessionId: string,
  runId: string,
  request: ReplaceAgentSelectionRequest,
  locale: SupportedLocale,
): Promise<AgentSelection> {
  return agentSelectionSchema.parse(
    await client.request<unknown>(`${runPath(sessionId, runId)}/selection`, {
      method: "PUT",
      auth: true,
      headers: { "Accept-Language": locale },
      body: request,
    }),
  );
}

/**
 * Confirms the saved selection for generation. A `202` confirmation and the
 * `200` replay of an accepted one both yield the run's snapshot.
 */
export async function confirmAgentSelection(
  client: HttpClient,
  sessionId: string,
  runId: string,
  { selectionRevision }: { selectionRevision: number },
  locale: SupportedLocale,
): Promise<AgentRun> {
  return agentRunSchema.parse(
    await client.request<unknown>(`${runPath(sessionId, runId)}/confirmation`, {
      method: "POST",
      auth: true,
      headers: { "Accept-Language": locale },
      body: { selectionRevision },
    }),
  );
}

/** Reads the latest result of a run: its stops and the run's own check. */
export async function getAgentRunResult(
  client: HttpClient,
  sessionId: string,
  runId: string,
  { locale, signal }: { locale: SupportedLocale; signal: AbortSignal },
): Promise<AgentResult> {
  return agentResultSchema.parse(
    await client.request<unknown>(`${runPath(sessionId, runId)}/result`, {
      auth: true,
      headers: { "Accept-Language": locale },
      signal,
    }),
  );
}

/**
 * Replaces the editable draft with the reviewed result, only while the
 * workspace is still at the sent revisions.
 */
export async function adoptAgentRunResult(
  client: HttpClient,
  sessionId: string,
  runId: string,
  request: AdoptAgentResultRequest,
  locale: SupportedLocale,
): Promise<PlanningSession> {
  return planningSessionSchema.parse(
    await client.request<unknown>(
      `${runPath(sessionId, runId)}/result/adoption`,
      {
        method: "POST",
        auth: true,
        headers: { "Accept-Language": locale },
        body: request,
      },
    ),
  );
}
