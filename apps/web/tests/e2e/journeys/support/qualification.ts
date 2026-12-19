import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  activateShortfallRelease,
  activateSpendingRelease,
  getModelKeyExposure,
  getModelState,
  queueModelTurns,
  resetModel,
  type ModelTurn,
} from "./agentHarness.js";
import {
  getJourneyEnv,
  getPlanningReleaseState,
  getPlanningSessionState,
  restoreHcmR1,
  type AgentRunState,
  type PlanningState,
} from "./journeyHarness.js";
import { planningApi } from "./planning.js";
import {
  apiAccessToken,
  groupsApi,
  prepareGroup,
  readBackendLogsSince,
  seedAccount,
  type SyntheticAccount,
} from "./travelGroups.js";

/**
 * Helpers of the qualification journeys, which run against whichever model
 * provider the harness is configured with:
 *
 * - `scripted` (the default): the journeys queue their own model turns and run
 *   on hcm-r1 with the other journeys.
 * - `real`: the runner was started with `JOURNEY_REAL_MODEL_SETTINGS`, so the
 *   harness sends model requests to the configured endpoint through its meter
 *   and has published hcm-r9. Only `qualification/` runs in this mode: the
 *   other journeys need the scripted provider, and every account in the
 *   database is a name the request scan looks for.
 *
 * Every difference between the two modes stays in this module.
 */
export type ModelMode = "scripted" | "real";

export const MODE: ModelMode =
  process.env.JOURNEY_MODEL === "real" ? "real" : "scripted";
export const isRealModel = MODE === "real";

/** The checked release the journeys plan on. */
export function journeyRelease(): { version: string; digest: string | null } {
  if (!isRealModel) return { version: "hcm-r1", digest: null };
  const release = JSON.parse(process.env.JOURNEY_RELEASE || "null") as {
    version: string;
    digest: string;
  } | null;
  if (!release) throw new Error("A real-model harness names no release.");
  return release;
}

/** How long a model stage may take before a journey stops waiting. */
export const STAGE_TIMEOUT = isRealModel ? 300_000 : 30_000;

/** Sets the test's time limit for the given number of model stages. */
export function allowStages(stages: number): void {
  test.setTimeout(isRealModel ? stages * STAGE_TIMEOUT + 120_000 : 120_000);
}

/** Queues the turns for the scripted provider; a real model needs none. */
export async function scripted(...turns: ModelTurn[]): Promise<void> {
  if (!isRealModel) await queueModelTurns(...turns);
}

/** Drops queued turns and recorded requests of the scripted provider. */
export async function resetProvider(): Promise<void> {
  if (!isRealModel) await resetModel();
}

async function control(path: string, body?: unknown): Promise<Response> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}${path}`, {
    method: body === undefined ? "GET" : "POST",
    ...(body === undefined
      ? {}
      : {
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        }),
  });
  expect(res.ok, `${path} answered ${res.status}`).toBe(true);
  return res;
}

/** Activates the release the journeys start from. */
export async function restoreRelease(): Promise<void> {
  if (isRealModel) await control("/agent/release/restore", {});
  else await restoreHcmR1();
}

/** Activates a release in which only seven places are eligible. */
export async function activateShortfall(): Promise<void> {
  await activateShortfallRelease();
}

/**
 * Activates the release a Save journey plans on. The scripted journey prices
 * Dinh Độc Lập, whose add-on a later release retires; hcm-r9 already prices
 * its places.
 */
export async function activatePricedRelease(): Promise<void> {
  if (!isRealModel) await activateSpendingRelease("checked");
}

/**
 * Activates a release that retires an option selected in the session's
 * draft: the first one in hcm-r9, the add-on of Dinh Độc Lập in hcm-r1.
 */
export async function retireSelectedOption(sessionId: string): Promise<void> {
  if (isRealModel) {
    await control("/agent/release/selected", { sessionId, change: "retired" });
  } else {
    await activateSpendingRelease("retiredAddOn");
  }
}

/**
 * Makes the provider's next generation answer a stop at the place with a
 * malformed start time, once. The scripted provider takes the malformed turn
 * and then `repaired`; the meter answers in place of the real model and lets
 * the repair through.
 */
export async function injectMalformedStopTime(
  date: string,
  place: string,
  repaired: ModelTurn,
): Promise<void> {
  if (isRealModel) {
    await control("/agent/meter/malformed-stop-time", { date, place });
    return;
  }
  await queueModelTurns(
    {
      output: {
        stops: [{ date, place, start: "9:00", end: "10:30", items: [] }],
      },
    },
    repaired,
  );
}

/** What the request scan looked for in one model request. */
export interface RequestScan {
  memberName: boolean;
  email: boolean;
  accessToken: boolean;
  key: boolean;
  unchecked: boolean;
}

/** One model request, as the meter or the scripted provider recorded it. */
export interface ModelCall {
  stage: string;
  status: number;
  /** `sent`, `refused` by a ceiling or `injected`; `sent` when scripted. */
  outcome: string;
  model: string | null;
  inputTokens: number | null;
  outputTokens: number | null;
  totalTokens: number | null;
  toolsDeclared: number | null;
  toolCalls: number | null;
  durationMs: number | null;
  /** Null for the scripted provider, whose bodies the journey scans itself. */
  scan: RequestScan | null;
  /** The request body; only the scripted provider keeps it. */
  body: string | null;
}

interface MeterState {
  ceilings: { requests: number; tokens: number };
  reached: string;
  calls: Array<Omit<ModelCall, "body"> & { at: string }>;
}

/** The ceilings of the meter and the one reached, if any. */
export async function meterLimits(): Promise<{
  ceilings: MeterState["ceilings"];
  reached: string;
} | null> {
  if (!isRealModel) return null;
  const { ceilings, reached } = (await (
    await control("/agent/meter")
  ).json()) as MeterState;
  return { ceilings, reached };
}

/** Every model request since the harness started, oldest first. */
export async function modelCalls(): Promise<ModelCall[]> {
  if (isRealModel) {
    const { calls } = (await (
      await control("/agent/meter")
    ).json()) as MeterState;
    return calls.map((call) => ({ ...call, body: null }));
  }
  const { requests } = await getModelState();
  return requests.map((request) => ({
    stage: request.stage,
    status: request.status,
    outcome: "sent",
    model: null,
    inputTokens: null,
    outputTokens: null,
    totalTokens: null,
    toolsDeclared: null,
    toolCalls: null,
    durationMs: null,
    scan: null,
    body: request.body,
  }));
}

/**
 * Marks where the journey's model requests and backend log start, so each
 * comparison sees only the requests of the runs that follow. The journeys run
 * one at a time.
 */
export async function markEvidence(): Promise<EvidenceMark> {
  const { controlUrl } = getJourneyEnv();
  const res = await fetch(`${controlUrl}/logs`);
  expect(res.ok).toBe(true);
  return {
    calls: (await modelCalls()).length,
    log: Number(res.headers.get("X-Log-Offset") ?? Number.NaN),
  };
}

export interface EvidenceMark {
  calls: number;
  log: number;
}

/** The model requests made since the mark. */
export async function modelCallsSince(
  mark: EvidenceMark,
): Promise<ModelCall[]> {
  return (await modelCalls()).slice(mark.calls);
}

/** One line of the sanitized run evidence the backend logs. */
export interface RunEvidence {
  runId: string;
  stage: string;
  kind: string;
  outcome: string;
  tool: string;
  origin: string;
  inputTokens: number | null;
  outputTokens: number | null;
}

/** The run evidence logged since the mark, in order. */
export async function runEvidenceSince(
  mark: EvidenceMark,
): Promise<RunEvidence[]> {
  const log = await readBackendLogsSince(mark.log);
  const field = (line: string, key: string) =>
    new RegExp(`\\b${key}=(\\S+)`).exec(line)?.[1] ?? "";
  const count = (line: string, key: string) => {
    const value = field(line, key);
    return value === "" ? null : Number(value);
  };
  return log
    .split("\n")
    .filter((line) => line.includes('msg="Agent run evidence"'))
    .map((line) => ({
      runId: field(line, "run_id"),
      stage: field(line, "stage"),
      kind: field(line, "kind"),
      outcome: field(line, "outcome"),
      tool: field(line, "tool"),
      origin: field(line, "origin"),
      inputTokens: count(line, "input_tokens"),
      outputTokens: count(line, "output_tokens"),
    }));
}

/**
 * The dispatches of a run that name no tool: its model calls, and one
 * reservation for each repair round, which carries no usage (the generation
 * stage's `reserveRepair`).
 */
export function untooledDispatches(
  evidence: RunEvidence[],
  runId: string,
): RunEvidence[] {
  return evidence.filter(
    (line) => line.runId === runId && line.kind === "dispatch" && !line.tool,
  );
}

/** The tools a run dispatched, by name, in order. */
export function dispatchedTools(
  evidence: RunEvidence[],
  runId: string,
): string[] {
  return evidence
    .filter(
      (line) => line.runId === runId && line.kind === "dispatch" && line.tool,
    )
    .map((line) => line.tool);
}

/**
 * The model requests since the mark are the model calls the session's newest
 * run recorded: as many, and with the same token usage where both report it.
 * The run records a model call, or the reservation of a repair round, as a
 * dispatch that names no tool. Attaches both as evidence.
 */
export async function expectMeteredCallsMatchRun(
  mark: EvidenceMark,
  sessionId: string,
): Promise<void> {
  const run = (await getPlanningSessionState(sessionId))!.runs.at(-1)!;
  const calls = await modelCallsSince(mark);
  const untooled = untooledDispatches(await runEvidenceSince(mark), run.runId);
  await attachEvidence(`model calls of ${run.runId}`, {
    mode: MODE,
    repairRounds: run.repairRounds,
    metered: calls.map((call) => ({ ...call, body: undefined })),
    recorded: untooled,
  });
  expect(calls.length, "metered model requests").toBeGreaterThan(0);
  expect(untooled.length - run.repairRounds, "recorded model calls").toBe(
    calls.length,
  );
  // The scripted provider reports the same usage for every turn.
  if (!isRealModel) return;
  for (const key of ["inputTokens", "outputTokens"] as const) {
    const metered = calls.map((call) => call[key]).filter((v) => v !== null);
    const logged = untooled.map((line) => line[key]).filter((v) => v !== null);
    expect(logged, `${key} the run recorded`).toHaveLength(metered.length);
    const sum = (values: Array<number | null>) =>
      values.reduce((total: number, value) => total + value!, 0);
    expect(sum(logged), `${key} the run recorded`).toBe(sum(metered));
  }
}

/** Attaches a JSON record to the test's report. */
export async function attachEvidence(
  name: string,
  value: unknown,
): Promise<void> {
  await test.info().attach(name, {
    body: JSON.stringify(value, null, 2),
    contentType: "application/json",
  });
}

/**
 * Looks for each member's name and email, any access token and the model key
 * in the model requests since the mark. The meter scans real requests in
 * memory; the scripted provider keeps its bodies, so they are scanned here.
 */
export async function expectRequestsHoldNoPersonalData(
  mark: EvidenceMark,
  members: SyntheticAccount[],
  tokens: string[],
): Promise<void> {
  const calls = await modelCallsSince(mark);
  expect(calls.length).toBeGreaterThan(0);
  if (isRealModel) {
    await attachEvidence(
      "request scan",
      calls.map((call) => call.scan),
    );
    for (const call of calls) {
      expect(call.scan).toEqual({
        memberName: false,
        email: false,
        accessToken: false,
        key: false,
        unchecked: false,
      });
    }
  } else {
    const bodies = calls.map((call) => call.body ?? "").join("\n");
    for (const member of members) {
      expect(bodies).not.toContain(member.displayName);
      expect(bodies.toLowerCase()).not.toContain(member.email.toLowerCase());
    }
    for (const token of tokens) expect(bodies).not.toContain(token);
    expect(bodies).not.toMatch(/eyJ[\w-]+\.[\w-]+\.[\w-]+/);
  }
  const exposure = await getModelKeyExposure();
  expect(exposure).toMatchObject({ inRequests: false, inLogs: false });
}

/**
 * A synthetic display name that no checked place contains: names such as Linh,
 * Minh and An are also words of place names, which the request scan would
 * report.
 */
export function syntheticName(first: string): string {
  return `${first} Q${randomUUID().slice(0, 4)}`;
}

/**
 * Interests that travelers save on their account page, as people do before
 * planning. The proposal scores and explains every candidate against them, so
 * a traveler without interests gives a real model nothing to rank by. Both
 * modes seed the same interests.
 */
const TRAVELER_INTERESTS: readonly string[][] = [
  ["history", "architecture"],
  ["food", "coffee"],
  ["art", "shopping"],
  ["nature", "local_life"],
];

/** Saves a member's interests through the product's own interests endpoint. */
async function saveInterests(
  account: SyntheticAccount,
  interestTags: readonly string[],
): Promise<void> {
  const token = await apiAccessToken(account);
  const saved = await groupsApi(token, "PUT", "/accounts/me/interests", {
    interestTags,
  });
  expect(saved.status, "saving the traveler's interests").toBe(200);
}

/**
 * Seeds a traveler with a synthetic name and, for a member, saved interests.
 * The index picks the interests, so the travelers of a group differ.
 */
export async function seedTraveler(
  first: string,
  role: "member" | "admin" = "member",
  index = 0,
): Promise<SyntheticAccount> {
  const account = await seedAccount(syntheticName(first), role);
  if (role === "member") {
    await saveInterests(
      account,
      TRAVELER_INTERESTS[index % TRAVELER_INTERESTS.length]!,
    );
  }
  return account;
}

/** Seeds an organizer and the other members of a group with a budget. */
export async function seedGroup(size: number): Promise<{
  groupId: string;
  groupName: string;
  members: SyntheticAccount[];
  tokens: Map<string, string>;
}> {
  const names = ["Linh", "Minh", "An", "Bao", "Chi", "Dung", "Giang", "Ha"];
  const members = await Promise.all(
    Array.from({ length: size }, (_, i) =>
      seedTraveler(`${names[i % names.length]}${i}`, "member", i),
    ),
  );
  const groupName = `Qualification ${randomUUID().slice(0, 6)}`;
  const [organizer, ...others] = members;
  const { groupId, tokens } = await prepareGroup(groupName, organizer!, others);
  const budget = await groupsApi(
    tokens.get(organizer!.accountId)!,
    "PATCH",
    `/groups/${groupId}`,
    { groupBudgetVnd: 3_000_000 * size },
  );
  expect(budget.status).toBe(200);
  return { groupId, groupName, members, tokens };
}

/** The ends a run can reach without the member acting again. */
const ENDED = ["completed", "limited", "failed"];
const SETTLED = ["awaiting_confirmation", ...ENDED];

/** Waits until the session's newest run stops working, and returns it. */
export async function waitForRunToSettle(
  sessionId: string,
  timeout = STAGE_TIMEOUT,
): Promise<{ state: PlanningState; run: AgentRunState }> {
  let latest: PlanningState | null = null;
  await expect
    .poll(
      async () => {
        latest = await getPlanningSessionState(sessionId);
        return SETTLED.includes(latest?.runs.at(-1)?.state ?? "");
      },
      { message: "the run settles", timeout, intervals: [1_000] },
    )
    .toBe(true);
  const state = latest as unknown as PlanningState;
  return { state, run: state.runs.at(-1)! };
}

/** Waits until the newest run leaves its proposal and generation behind. */
export async function waitForRunToEnd(
  sessionId: string,
  timeout = STAGE_TIMEOUT,
): Promise<{ state: PlanningState; run: AgentRunState }> {
  let latest: PlanningState | null = null;
  await expect
    .poll(
      async () => {
        latest = await getPlanningSessionState(sessionId);
        return ENDED.includes(latest?.runs.at(-1)?.state ?? "");
      },
      { message: "the run ends", timeout, intervals: [1_000] },
    )
    .toBe(true);
  const state = latest as unknown as PlanningState;
  return { state, run: state.runs.at(-1)! };
}

export interface ProposalPlace {
  placeId: string;
  nameVi: string;
  nameEn: string;
  indoorOutdoor: string;
  available: boolean;
}

export interface Proposal {
  runId: string;
  kind: "complete" | "partial";
  release: { version: string };
  candidates: Array<{
    place: ProposalPlace;
    scores: Array<{ participantId: string; score: number; rationale: string }>;
  }>;
  dayFrame: Array<{ date: string; period: string; placeIds: string[] }>;
  selection: {
    selectionRevision: number;
    confirmed: boolean;
    pinnedPlaceIds: string[];
    removedPlaceIds: string[];
  } | null;
}

const runPath = (sessionId: string, runId: string) =>
  `/planning-sessions/${sessionId}/agent-runs/${runId}`;

/** Reads the run's proposal as its creator. */
export async function readProposal(
  token: string,
  sessionId: string,
  runId: string,
): Promise<Proposal> {
  const read = await planningApi<Proposal>(
    token,
    "GET",
    `${runPath(sessionId, runId)}/proposal`,
  );
  expect(read.status).toBe(200);
  return read.body;
}

/**
 * A complete proposal of 8–12 distinct places of the active release, with a
 * day frame by time of day over those places. Each place scores each selected
 * participant from 0 to 10 with one sentence. Whether the sentence fits the
 * participant and cites only checked facts is judged by a person.
 *
 * Eligibility is the backend's: the proposal check leaves out every place the
 * run's release does not make eligible, so a complete proposal of the active
 * release holds only eligible places.
 */
export async function expectCheckedProposal(
  proposal: Proposal,
  participantIds: string[],
  dates: string[],
): Promise<void> {
  expect(proposal.kind).toBe("complete");
  const { activeRelease } = await getPlanningReleaseState();
  expect(proposal.release.version).toBe(activeRelease);
  const places = proposal.candidates.map((candidate) => candidate.place);
  expect(places.length).toBeGreaterThanOrEqual(8);
  expect(places.length).toBeLessThanOrEqual(12);
  const ids = places.map((place) => place.placeId);
  expect(new Set(ids).size).toBe(ids.length);
  for (const place of places) {
    expect(place.available, `${place.placeId} is in the release`).toBe(true);
  }
  for (const { place, scores } of proposal.candidates) {
    expect(
      scores.map((score) => score.participantId).sort(),
      `${place.placeId} scores every participant once`,
    ).toEqual([...participantIds].sort());
    for (const { score, rationale } of scores) {
      expect(score).toBeGreaterThanOrEqual(0);
      expect(score).toBeLessThanOrEqual(10);
      expect(rationale.trim()).not.toBe("");
      expect(rationale).not.toContain("\n");
    }
  }
  expect(proposal.dayFrame.length).toBeGreaterThan(0);
  for (const entry of proposal.dayFrame) {
    expect(dates).toContain(entry.date);
    expect(entry.period).toMatch(/^(morning|afternoon|evening|night)$/);
    expect(entry.placeIds.length).toBeGreaterThan(0);
    for (const placeId of entry.placeIds) expect(ids).toContain(placeId);
  }
}

/** The proposal as the evidence keeps it: places, scores and day frame. */
export async function attachProposal(proposal: Proposal): Promise<void> {
  await attachEvidence(`proposal of ${proposal.runId}`, {
    release: proposal.release,
    candidates: proposal.candidates.map(({ place, scores }) => ({
      placeId: place.placeId,
      name: place.nameVi,
      scores,
    })),
    dayFrame: proposal.dayFrame,
  });
}

/** The proposal list and the day frame are shown on the run page. */
export async function expectProposalShown(
  page: Page,
  sessionId: string,
  places: number,
): Promise<void> {
  await page.goto(`/plans/${sessionId}/agent`);
  await expect(
    page.getByRole("list", { name: "Địa điểm đề xuất" }).locator(":scope > li"),
  ).toHaveCount(places);
  await expect(
    page.getByRole("region", { name: "Khung lịch dự kiến" }),
  ).toBeVisible();
}

export interface ResultStop {
  stopId: string;
  place: ProposalPlace;
  startMinute: number;
  endMinute: number;
}

export interface AgentResult {
  runId: string;
  itinerary: Array<{ date: string; stops: ResultStop[] }>;
  validation: {
    state: "valid" | "invalid" | "unchecked";
    spending: { totalVnd: number } | null;
    violations: Array<{ code: string }>;
    warnings: Array<{ code: string }>;
  };
}

/** Reads the run's checked result as its creator. */
export async function readResult(
  token: string,
  sessionId: string,
  runId: string,
): Promise<AgentResult> {
  const read = await planningApi<AgentResult>(
    token,
    "GET",
    `${runPath(sessionId, runId)}/result`,
  );
  expect(read.status).toBe(200);
  return read.body;
}

export function resultPlaceIds(result: AgentResult): string[] {
  return result.itinerary.flatMap((day) =>
    day.stops.map((stop) => stop.place.placeId),
  );
}

/** Reads the run snapshot as its creator. */
export async function readRun(token: string, sessionId: string, runId: string) {
  const read = await planningApi<{
    state: string;
    outcome: { code: string; message: string; severity: string } | null;
  }>(token, "GET", runPath(sessionId, runId));
  expect(read.status).toBe(200);
  return read.body;
}

/** The run's warning is announced as an alert, written and drawn in red. */
export async function expectRedWarning(
  page: Page,
  message: string,
): Promise<void> {
  const warning = page.getByRole("alert").filter({ hasText: message });
  await expect(warning).toBeVisible();
  const [red, green, blue] = await warning.evaluate((node) => {
    const canvas = document.createElement("canvas").getContext("2d")!;
    canvas.fillStyle = getComputedStyle(node).color;
    canvas.fillRect(0, 0, 1, 1);
    return [...canvas.getImageData(0, 0, 1, 1).data];
  });
  expect(red).toBeGreaterThan(green! + 50);
  expect(red).toBeGreaterThan(blue! + 50);
}

/**
 * The run ended with a draft the backend checked: valid, or limited with a
 * red warning that names its limit. Its counted tool calls stay within twelve
 * and include the backend's spending and validation checks.
 */
export async function expectCheckedEnd(
  page: Page,
  token: string,
  sessionId: string,
  run: AgentRunState,
  evidence: RunEvidence[],
): Promise<AgentResult> {
  expect(run.toolAttempts).toBeLessThanOrEqual(12);
  const tools = dispatchedTools(evidence, run.runId);
  expect(tools).toContain("compute_cost");
  expect(tools).toContain("validate_plan");
  const result = await readResult(token, sessionId, run.runId);
  expect(result.validation.spending).not.toBeNull();
  await page.goto(`/plans/${sessionId}/agent`);
  if (run.state === "completed") {
    expect(result.validation.state).toBe("valid");
    await expect(page.getByText("Đã kiểm tra: hợp lệ")).toBeVisible();
  } else {
    expect(run.state).toBe("limited");
    const { outcome } = await readRun(token, sessionId, run.runId);
    expect(outcome).toMatchObject({ code: run.outcome, severity: "error" });
    await expectRedWarning(page, outcome!.message);
  }
  return result;
}

/**
 * Applies a limited run's result to the draft; a valid result already is the
 * draft. Leaves the page on the planner.
 */
export async function adoptResult(
  page: Page,
  sessionId: string,
  run: AgentRunState,
): Promise<void> {
  if (run.state !== "completed") {
    await page.goto(`/plans/${sessionId}/agent`);
    await page.locator("[data-adopt]").click();
    await page.getByRole("button", { name: "Thay bằng kết quả này" }).click();
    await expect(
      page.getByText("Kết quả đã thay các điểm dừng trong bản nháp.").first(),
    ).toBeVisible();
  }
  await page.goto(`/plans/${sessionId}`);
}

/** The session's draft as the API returns it to the creator. */
export interface SessionDraft {
  draft: {
    draftRevision: number;
    itinerary: Array<{
      date: string;
      stops: Array<{
        stopId: string;
        place: ProposalPlace;
        startMinute: number;
        endMinute: number;
        selections: Array<{
          participantId: string;
          options: Array<{
            optionId: string;
            name: string;
            priceVnd: number | null;
            quantity?: number;
          }>;
        }>;
      }>;
    }>;
  };
}

export async function readSessionDraft(
  token: string,
  sessionId: string,
): Promise<SessionDraft["draft"]> {
  const read = await planningApi<SessionDraft>(
    token,
    "GET",
    `/planning-sessions/${sessionId}`,
  );
  expect(read.status).toBe(200);
  return read.body.draft;
}

/** The sum of every checked selection of the draft, at the active release. */
export function sumOfSelections(draft: SessionDraft["draft"]): number {
  return draft.itinerary
    .flatMap((day) => day.stops)
    .flatMap((stop) => stop.selections)
    .flatMap((selection) => selection.options)
    .reduce(
      (sum, option) => sum + (option.priceVnd ?? 0) * (option.quantity ?? 1),
      0,
    );
}

/** A VND amount as the planner shows it, such as `85.000 ₫`. */
export function shownVnd(amount: number): RegExp {
  const digits = amount.toLocaleString("vi-VN").replace(/\./g, "\\.");
  return new RegExp(`(^|\\D)${digits}\\s₫`);
}

/** A Save body for the evaluation the member reviewed. */
export function saveBody(
  sessionId: string,
  evaluation: {
    inputRevision: number;
    draftRevision: number;
    estimateDigest: string;
  },
) {
  return {
    sessionId,
    inputRevision: evaluation.inputRevision,
    draftRevision: evaluation.draftRevision,
    estimateDigest: evaluation.estimateDigest,
  };
}
