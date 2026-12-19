import { randomUUID } from "node:crypto";
import { expect } from "@playwright/test";
import {
  getJourneyEnv,
  getPlanningSessionState,
  type PlanningState,
} from "./journeyHarness.js";
import { planningApi } from "./planning.js";

/**
 * Helpers of Agent Mode journeys. The model is the harness's scripted
 * provider: each model request takes the next queued turn, first in first out,
 * and fails when none is left.
 */

export type ProviderFailure =
  "unavailable" | "throttled" | "quotaExhausted" | "spendCapReached";

export interface ModelTurn {
  toolCalls?: Array<{ name: string; arguments: unknown }>;
  output?: unknown;
  text?: string;
  failure?: ProviderFailure;
  /** The turn waits until `releaseModelTurn` of this name. */
  hold?: string;
}

export interface ModelRequest {
  /** `proposal` or `draft`, by the output the request asks for. */
  stage: string;
  body: string;
  status: number;
  at: string;
}

export interface ModelState {
  pending: number;
  held: string[];
  requests: ModelRequest[];
}

/**
 * hcm-r1 places that are free to enter and have a checked zero-priced option,
 * in ID order. The shortfall release keeps only the first seven eligible.
 */
export const FREE_PLACES = [
  "p005",
  "p008",
  "p009",
  "p010",
  "p014",
  "p015",
  "p016",
  "p018",
  "p020",
  "p024",
] as const;

/** A traveler's suitability of a place, as the model reports it. */
export interface Fit {
  score: number;
  rationale: string;
}

// Neutral on purpose: a rationale may state no unchecked fact.
const NEUTRAL_FIT: Fit = {
  score: 8,
  rationale: "Địa điểm phù hợp với chuyến đi.",
};

/**
 * A proposal that scores every place for every traveler. The backend reads
 * get_profile, search_places and get_menu before the model's first proposal
 * turn and offers it no tools, so this answer is the stage's only turn.
 */
export function proposalTurn({
  date,
  travelers = ["traveler-1"],
  places = FREE_PLACES,
  fit = () => NEUTRAL_FIT,
  dayFrame = [{ period: "morning", placeIds: [places[0]!] }],
}: {
  date: string;
  travelers?: string[];
  places?: readonly string[];
  fit?: (member: string) => Fit;
  dayFrame?: Array<{ period: "morning" | "afternoon"; placeIds: string[] }>;
}): ModelTurn {
  return {
    output: {
      candidates: places.map((place) =>
        travelers.length > COMPACT_PROPOSAL_ABOVE
          ? compactCandidate(place, travelers, fit)
          : {
              place,
              scores: travelers.map((member) => ({ member, ...fit(member) })),
            },
      ),
      dayFrame: dayFrame.map((entry) => ({ date, ...entry })),
    },
  };
}

/**
 * Above eight travelers the backend asks for compact candidates: scores and
 * reason indexes in travelers order, and each distinct rationale once.
 */
const COMPACT_PROPOSAL_ABOVE = 8;

function compactCandidate(
  place: string,
  travelers: string[],
  fit: (member: string) => Fit,
) {
  const fits = travelers.map(fit);
  const rationales = [...new Set(fits.map((f) => f.rationale))];
  return {
    place,
    scores: fits.map((f) => f.score),
    rationales,
    reasonIndexes: fits.map((f) => rationales.indexOf(f.rationale)),
  };
}

/** A generated schedule of one free visit to the post office. */
export function draftTurn(
  date: string,
  travelers: string[] = ["traveler-1"],
): ModelTurn {
  return {
    output: {
      stops: [
        {
          date,
          place: "p014",
          start: "09:00",
          end: "09:45",
          items: [{ item: "p014-m1", qty: 1, for: travelers }],
        },
      ],
    },
  };
}

/** Opens an Agent session over HTTP and returns its ID. */
export async function openAgentSession(
  token: string,
  body: Record<string, unknown>,
): Promise<string> {
  const started = await planningApi<{ sessionId: string }>(
    token,
    "POST",
    "/planning-sessions",
    { ...body, mode: "agent" },
  );
  expect(started.status).toBe(201);
  return started.body.sessionId;
}

/** Queues the turns, starts a run of the new session and returns its ID. */
export async function startAgentRun(
  token: string,
  sessionId: string,
  ...turns: ModelTurn[]
): Promise<string> {
  await queueModelTurns(...turns);
  const run = await planningApi<{ runId: string }>(
    token,
    "POST",
    `/planning-sessions/${sessionId}/agent-runs`,
    { inputRevision: 1 },
    { "Idempotency-Key": randomUUID() },
  );
  expect(run.status).toBe(202);
  return run.body.runId;
}

/** Confirms the run's first selection, however the server answers. */
export async function confirmAgentRun<T = unknown>(
  token: string,
  sessionId: string,
  runId: string,
) {
  return await planningApi<T>(
    token,
    "POST",
    `/planning-sessions/${sessionId}/agent-runs/${runId}/confirmation`,
    { selectionRevision: 1 },
  );
}

async function control<T = unknown>(
  method: "GET" | "POST",
  path: string,
  body?: unknown,
): Promise<T> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}${path}`, {
    method,
    ...(body === undefined
      ? {}
      : {
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        }),
  });
  expect(res.ok, `${method} ${path} answered ${res.status}`).toBe(true);
  return (res.status === 204 ? null : await res.json()) as T;
}

export async function queueModelTurns(...turns: ModelTurn[]): Promise<void> {
  await control("POST", "/agent/model/turns", { turns });
}

export async function releaseModelTurn(hold: string): Promise<void> {
  await control("POST", "/agent/model/release", { hold });
}

/** Drops queued turns and recorded requests, and fails held turns. */
export async function resetModel(): Promise<void> {
  await control("POST", "/agent/model/reset");
}

export async function getModelState(): Promise<ModelState> {
  return await control<ModelState>("GET", "/agent/model");
}

export async function waitForHeldTurn(hold: string): Promise<void> {
  await expect
    .poll(async () => (await getModelState()).held, {
      message: `a model request is held at ${hold}`,
      timeout: 15_000,
    })
    .toContain(hold);
}

/**
 * An access token of the account that expires after the given seconds. A
 * product sign-in issues one that lasts ten minutes.
 */
export async function issueExpiringAccessToken(
  accountId: string,
  expiresInSeconds: number,
): Promise<string> {
  const { accessToken } = await control<{ accessToken: string }>(
    "POST",
    "/agent/tokens/expiring",
    { accountId, expiresInSeconds },
  );
  return accessToken;
}

/** Replaces the API handler in place, as a restarted server would. */
export async function restartApi(): Promise<void> {
  await control("POST", "/agent/api/restart");
}

/** Ends the run's claim now instead of after its lease. */
export async function endRunClaim(runId: string): Promise<void> {
  await control("POST", "/agent/runs/end-claim", { runId });
}

/** Moves the run's admission to the previous Ho Chi Minh City day. */
export async function backdateRunAdmission(runId: string): Promise<void> {
  await control("POST", "/agent/runs/backdate", { runId });
}

/** Sets the journey harness backend clock to an RFC3339 timestamp. */
export async function setBackendClock(nowIso: string): Promise<void> {
  await control("POST", "/agent/clock", { now: nowIso });
}

/** Advances the journey harness backend clock by the given number of seconds. */
export async function advanceBackendClock(seconds: number): Promise<void> {
  await control("POST", "/agent/clock", { advanceSeconds: seconds });
}

/** Resets the journey harness backend clock back to real time. */
export async function resetBackendClock(): Promise<void> {
  await control("POST", "/agent/clock/reset");
}

/**
 * Activates a release in which only seven places are eligible.
 * `restoreHcmR1` undoes it.
 */
export async function activateShortfallRelease(): Promise<void> {
  await control("POST", "/agent/release/shortfall");
}

/** Waits until the session's newest run reaches the state. */
export async function waitForRunState(
  sessionId: string,
  state: string,
): Promise<PlanningState> {
  let latest: PlanningState | null = null;
  await expect
    .poll(
      async () => {
        latest = await getPlanningSessionState(sessionId);
        const run = latest?.runs.at(-1);
        return run?.outcome ? `${run.state}/${run.outcome}` : run?.state;
      },
      { message: `the run reaches ${state}`, timeout: 30_000 },
    )
    .toBe(state);
  return latest as unknown as PlanningState;
}

/**
 * A release of the spending and Save journeys, which price Dinh Độc Lập at
 * 70,000 VND with 15,000 and 20,000 VND add-ons. Each one but `checked` then
 * changes one fact: the admission price, an add-on's charge, an add-on's
 * availability or the place's hours on the holiday. `restoreHcmR1` undoes it.
 */
export type SpendingRelease =
  "checked" | "repriced" | "unresolvedAddOn" | "retiredAddOn" | "holidayClosed";

export async function activateSpendingRelease(
  variant: SpendingRelease,
  holiday?: string,
): Promise<void> {
  await control("POST", "/agent/release/spending", { variant, holiday });
}

/**
 * Whether the model API key the product sent shows up in a recorded request
 * body or in the backend log. The key stays in the harness.
 */
export async function getModelKeyExposure(): Promise<{
  received: boolean;
  inRequests: boolean;
  inLogs: boolean;
}> {
  return await control("GET", "/agent/model/key-exposure");
}
