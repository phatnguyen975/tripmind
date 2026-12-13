import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import {
  activateShortfallRelease,
  backdateRunAdmission,
  draftTurn,
  endRunClaim,
  getModelState,
  proposalTurn,
  queueModelTurns,
  releaseModelTurn,
  resetModel,
  restartApi,
  toolRoundTurn,
  waitForHeldTurn,
  waitForRunState,
  FREE_PLACES,
  type ModelTurn,
} from "../support/agentHarness.js";
import {
  getPlanningSessionState,
  restoreHcmR1,
} from "../support/journeyHarness.js";
import { startPlanThroughForm } from "../support/plannerPage.js";
import {
  individualStartBody,
  planningApi,
  tripDate,
} from "../support/planning.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);

/** Starts an individual Agent session of one member over HTTP. */
async function agentSession(name: string) {
  const account = await seedAccount(name);
  const token = await apiAccessToken(account);
  const started = await planningApi<{ sessionId: string }>(
    token,
    "POST",
    "/planning-sessions",
    { ...individualStartBody(date), mode: "agent" },
  );
  expect(started.status).toBe(201);
  return { token, sessionId: started.body.sessionId };
}

/** Queues the turns and starts a run of the session. */
async function startRun(
  { token, sessionId }: { token: string; sessionId: string },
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

/** Runs a session to a checked proposal and confirms it with the turns. */
async function confirmedRun(name: string, ...turns: ModelTurn[]) {
  const session = await agentSession(name);
  const runId = await startRun(session, proposalTurn({ date }));
  await waitForRunState(session.sessionId, "awaiting_confirmation");
  await queueModelTurns(...turns);
  const confirmed = await planningApi(
    session.token,
    "POST",
    `/planning-sessions/${session.sessionId}/agent-runs/${runId}/confirmation`,
    { selectionRevision: 1 },
  );
  expect(confirmed.status).toBe(202);
  return { ...session, runId };
}

test.describe("Agent Mode journey harness readiness (FEAT-006-T12.1)", () => {
  test.beforeEach(async () => {
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await restoreHcmR1();
  });

  test("T12.1-AC-01: a browser start reaches a proposal from the scripted provider", async ({
    browser,
  }) => {
    const sessions = new MemberSessions(browser);
    const account = await seedAccount("Agent Linh");
    const { page } = await sessions.open(account);
    await queueModelTurns(
      toolRoundTurn(["traveler-1"]),
      proposalTurn({ date }),
    );

    const sessionId = await startPlanThroughForm(page, { agent: true, date });
    await page.getByRole("button", { name: "Tìm địa điểm" }).click();
    await waitForRunState(sessionId, "awaiting_confirmation");
    await page.goto(`/plans/${sessionId}/agent`);
    await expect(
      page
        .getByRole("list", { name: "Địa điểm đề xuất" })
        .locator(":scope > li"),
    ).toHaveCount(FREE_PLACES.length);

    // AC-02: the requests the provider received, for privacy scans.
    const { pending, requests } = await getModelState();
    expect(pending).toBe(0);
    expect(requests.map((r) => [r.stage, r.status])).toEqual([
      ["proposal", 200],
      ["proposal", 200],
    ]);
    const sent = requests.map((r) => r.body).join("\n");
    expect(sent).toContain("traveler-1");
    expect(sent).not.toContain(account.email);
    expect(sent).not.toContain(account.displayName);

    // AC-04: the checked zero-priced free-entry option reached the model.
    const messages = (
      JSON.parse(requests[1]!.body) as {
        messages: Array<{ role: string; content?: string }>;
      }
    ).messages;
    const menu = messages
      .filter((m) => m.role === "tool")
      .map((m) => JSON.parse(m.content!) as { menus?: unknown[] })
      .find((result) => result.menus);
    expect(menu?.menus).toEqual([
      expect.objectContaining({
        place: "p014",
        options: expect.arrayContaining([
          expect.objectContaining({
            item: "p014-m1",
            priceVnd: 0,
            visitChargeRelation: "coversVisit",
          }),
        ]),
      }),
    ]);

    // AC-04: the persisted run, revisions, schedules and events.
    const state = (await getPlanningSessionState(sessionId))!;
    expect(state.runs).toEqual([
      expect.objectContaining({
        stage: "proposal",
        state: "awaiting_confirmation",
        outcome: null,
        toolAttempts: 3,
        repairRounds: 0,
        selectionRevision: 1,
      }),
    ]);
    expect(state.runs[0]!.processingMs).toBeGreaterThanOrEqual(0);
    expect(state.session.draftRevision).toBe(1);
    expect(state.scheduleCount).toBe(0);
    expect(state.saveRequestCount).toBe(0);
    expect(state.events[0]).toEqual(
      expect.objectContaining({
        mode: "agent",
        kind: "planning_started",
        occurredAt: expect.any(String),
      }),
    );
    await sessions.closeAll();
  });

  test("T12.1-AC-03: a held run resumes on the same run after an API restart", async () => {
    const session = await agentSession("Agent Restart");
    const runId = await startRun(
      session,
      toolRoundTurn(["traveler-1"]),
      { ...proposalTurn({ date }), hold: "before-restart" },
      proposalTurn({ date }),
    );
    await waitForHeldTurn("before-restart");
    const held = (await getPlanningSessionState(session.sessionId))!;
    expect(held.runs[0]!.toolAttempts).toBe(3);

    await restartApi();
    await endRunClaim(runId);

    const resumed = await waitForRunState(
      session.sessionId,
      "awaiting_confirmation",
    );
    expect(resumed.runs).toEqual([
      expect.objectContaining({ runId, toolAttempts: 3 }),
    ]);
    // The held request ended with the restarted handler.
    expect((await getModelState()).held).toEqual([]);

    await backdateRunAdmission(runId);
    const backdated = (await getPlanningSessionState(session.sessionId))!;
    const day = (at: string) =>
      new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Ho_Chi_Minh" }).format(
        new Date(at),
      );
    expect(day(backdated.runs[0]!.admittedAt)).toBe(
      day(new Date(Date.now() - 24 * 60 * 60 * 1000).toISOString()),
    );
  });

  test("T12.1-AC-02: a released generation turn repairs a malformed output into a draft", async () => {
    const { sessionId } = await confirmedRun(
      "Agent Repair",
      { text: "not a schedule", hold: "generation" },
      draftTurn(date),
    );
    await waitForHeldTurn("generation");
    await releaseModelTurn("generation");

    const state = await waitForRunState(sessionId, "completed");
    expect(state.runs[0]).toEqual(
      expect.objectContaining({ stage: "generation", repairRounds: 1 }),
    );
    expect(state.session.draftRevision).toBeGreaterThan(1);
    expect(JSON.stringify(state.session.draft)).toContain('"p014"');
    expect((await getModelState()).requests.at(-1)!.stage).toBe("draft");
  });

  test("T12.1-AC-02: a provider failure and an exhausted allowance end the run", async () => {
    const failed = await agentSession("Agent Failure");
    await startRun(failed, { failure: "unavailable" });
    await waitForRunState(failed.sessionId, "failed/providerUnavailable");

    await resetModel();
    const exhausted = await agentSession("Agent Allowance");
    await startRun(exhausted, { failure: "spendCapReached" });
    await waitForRunState(exhausted.sessionId, "limited/providerLimit");
  });

  test("T12.1-AC-02: a shortfall proposal is reported as a shortfall", async () => {
    await activateShortfallRelease();
    const session = await agentSession("Agent Shortfall");
    await startRun(
      session,
      proposalTurn({ date, places: FREE_PLACES.slice(0, 7) }),
    );
    await waitForRunState(session.sessionId, "failed/candidateShortfall");
  });
});
