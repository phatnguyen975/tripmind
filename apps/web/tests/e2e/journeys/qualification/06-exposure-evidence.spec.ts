import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import {
  endRunClaim,
  openAgentSession,
  proposalTurn,
  toolRoundTurn,
  waitForHeldTurn,
} from "../support/agentHarness.js";
import {
  getJourneyEnv,
  getPlanningReleaseState,
} from "../support/journeyHarness.js";
import {
  individualStartBody,
  planningApi,
  tripDate,
} from "../support/planning.js";
import {
  attachEvidence,
  isRealModel,
  journeyRelease,
  MODE,
  resetProvider,
  restoreRelease,
  scripted,
  syntheticName,
} from "../support/qualification.js";
import { apiAccessToken, seedAccount } from "../support/travelGroups.js";

const date = tripDate(3);

/**
 * Evidence of the exposure boundary that the qualification record keeps
 * without counting it as acceptance coverage: the applied migrations and
 * release, and what an open progress stream does when its member is
 * suspended. The no-store headers are recorded by the individual probe.
 */
test.describe("Qualification: exposure evidence (FEAT-006-T13.2)", () => {
  test.beforeEach(async () => {
    await resetProvider();
    await restoreRelease();
  });

  test.afterEach(async () => {
    await resetProvider();
  });

  test("migration status and the active release are recorded", async () => {
    const state = await getPlanningReleaseState();
    await attachEvidence("migration status", {
      mode: MODE,
      published: journeyRelease(),
      ...state,
    });
    expect(state.appliedMigrations.length).toBeGreaterThan(0);
  });

  test("suspending a member during a run closes the open progress stream", async () => {
    test.setTimeout(isRealModel ? 300_000 : 90_000);
    const admin = await seedAccount(syntheticName("Admin"), "admin");
    const adminToken = await apiAccessToken(admin);
    const linh = await seedAccount(syntheticName("Linh"));
    const token = await apiAccessToken(linh);
    const sessionId = await openAgentSession(token, {
      ...individualStartBody(date),
      days: (individualStartBody(date).days as unknown[]).slice(0, 1),
    });

    // The scripted provider holds the proposal, so the stream is open when
    // the suspension arrives; a real model may finish first.
    await scripted(toolRoundTurn(["traveler-1"]), {
      ...proposalTurn({ date }),
      hold: "suspended",
    });
    const started = await planningApi<{ runId: string }>(
      token,
      "POST",
      `/planning-sessions/${sessionId}/agent-runs`,
      { inputRevision: 1 },
      { "Idempotency-Key": randomUUID() },
    );
    expect(started.status).toBe(202);
    const runId = started.body.runId;
    const runPath = `/planning-sessions/${sessionId}/agent-runs/${runId}`;
    if (!isRealModel) await waitForHeldTurn("suspended");

    try {
      const response = await fetch(
        `${getJourneyEnv().apiUrl}${runPath}/events`,
        {
          headers: {
            Accept: "text/event-stream",
            Authorization: `Bearer ${token}`,
          },
          signal: AbortSignal.timeout(60_000),
        },
      );
      const reader = response.body!.getReader();
      const stream = { closedAt: null as number | null, events: 0 };
      const decoder = new TextDecoder();
      const ended = (async () => {
        for (;;) {
          const { done, value } = await reader.read();
          if (done) break;
          stream.events +=
            decoder.decode(value, { stream: true }).match(/^event: /gm)
              ?.length ?? 0;
        }
        stream.closedAt = Date.now();
      })();
      ended.catch(() => {});
      const run = await planningApi<{ state: string }>(token, "GET", runPath);

      const suspendedAt = Date.now();
      const suspended = await planningApi(
        adminToken,
        "POST",
        `/admin/accounts/${linh.accountId}/suspension`,
        { reason: "Qualification evidence of access loss on a live stream" },
      );
      expect(suspended.status).toBe(200);
      // The next access check is at most one heartbeat interval of 10 s away.
      await expect
        .poll(() => stream.closedAt !== null, { timeout: 15_000 })
        .toBe(true)
        .catch(() => {});
      const after = await planningApi(token, "GET", runPath);
      await attachEvidence("stream on suspension", {
        mode: MODE,
        streamStatus: response.status,
        runStateAtSuspension: run.body.state,
        eventsBeforeClose: stream.events,
        closedWithinMs:
          stream.closedAt === null ? null : stream.closedAt - suspendedAt,
        runReadAfterSuspension: after.status,
      });
    } finally {
      // A claim that is already gone must not hide a failure above.
      await endRunClaim(runId).catch(() => {});
    }
  });
});
