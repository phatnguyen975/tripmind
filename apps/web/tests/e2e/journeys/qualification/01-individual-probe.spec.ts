import { expect, test } from "@playwright/test";
import { proposalTurn, toolRoundTurn } from "../support/agentHarness.js";
import { startPlanThroughForm } from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  allowStages,
  attachEvidence,
  attachProposal,
  expectCheckedProposal,
  expectMeteredCallsMatchRun,
  expectProposalShown,
  isRealModel,
  journeyRelease,
  markEvidence,
  meterLimits,
  modelCallsSince,
  readProposal,
  resetProvider,
  restoreRelease,
  scripted,
  syntheticName,
  waitForRunToSettle,
} from "../support/qualification.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);

test.describe("Qualification: individual probe (FEAT-006-T13.2)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetProvider();
    await restoreRelease();
  });

  test.afterEach(async () => {
    await resetProvider();
    await sessions.closeAll();
  });

  test("T13.2-AC-01: an individual one-day run reaches a scored proposal with a day frame", async () => {
    allowStages(1);
    const linh = await seedAccount(syntheticName("Linh"));
    const token = await apiAccessToken(linh);
    const { page } = await sessions.open(linh);
    const sessionId = await startPlanThroughForm(page, { agent: true, date });

    const mark = await markEvidence();
    await scripted(
      toolRoundTurn(["traveler-1"]),
      proposalTurn({
        date,
        dayFrame: [
          { period: "morning", placeIds: ["p014"] },
          { period: "afternoon", placeIds: ["p024"] },
        ],
      }),
    );
    await page
      .getByRole("button", { name: "Tìm địa điểm", exact: true })
      .click();
    const { run } = await waitForRunToSettle(sessionId);
    expect(run.state).toBe("awaiting_confirmation");

    const proposal = await readProposal(token, sessionId, run.runId);
    await attachProposal(proposal);
    await expectCheckedProposal(proposal, [linh.accountId], [date]);
    expect(proposal.release.version).toBe(journeyRelease().version);
    await expectProposalShown(page, sessionId, proposal.candidates.length);

    // The model accepted the proposal stage's tool declarations and answered
    // with output the backend accepted.
    const calls = await modelCallsSince(mark);
    expect(calls.every((call) => call.stage === "proposal")).toBe(true);
    expect(calls.every((call) => call.status === 200)).toBe(true);
    if (isRealModel) {
      expect(calls[0]!.toolsDeclared).toBe(3);
    }
    await attachEvidence("meter ceilings", await meterLimits());
    await expectMeteredCallsMatchRun(mark, sessionId);

    // Exposure evidence, not acceptance coverage: protected reads are not
    // stored by caches.
    const runPath = `/planning-sessions/${sessionId}/agent-runs/${run.runId}`;
    const reads = [
      `/planning-sessions/${sessionId}`,
      `/planning-sessions/${sessionId}/evaluation`,
      runPath,
      `${runPath}/proposal`,
    ];
    const headers: Record<string, { status: number; cacheControl: string }> =
      {};
    for (const path of reads) {
      const read = await planningApi(token, "GET", path);
      headers[path.replace(sessionId, ":session").replace(run.runId, ":run")] =
        {
          status: read.status,
          cacheControl: read.headers.get("Cache-Control") ?? "",
        };
    }
    await attachEvidence("no-store headers", headers);
  });
});
