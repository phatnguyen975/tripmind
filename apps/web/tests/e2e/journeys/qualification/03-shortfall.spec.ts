import { expect, test } from "@playwright/test";
import {
  draftTurn,
  FREE_PLACES,
  getModelState,
  proposalTurn,
  toolRoundTurn,
} from "../support/agentHarness.js";
import { getPlanningSessionState } from "../support/journeyHarness.js";
import { startPlanThroughForm } from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  activateShortfall,
  allowStages,
  attachProposal,
  expectMeteredCallsMatchRun,
  isRealModel,
  journeyRelease,
  markEvidence,
  modelCallsSince,
  readProposal,
  readRun,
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

test.describe("Qualification: candidate shortfall (FEAT-006-T13.2)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetProvider();
    await restoreRelease();
  });

  test.afterEach(async () => {
    await restoreRelease();
    await resetProvider();
    await sessions.closeAll();
  });

  test("T13.2-AC-02: with seven eligible places the proposal is explained and cannot be confirmed", async () => {
    allowStages(1);
    await activateShortfall();
    const linh = await seedAccount(syntheticName("Linh"));
    const token = await apiAccessToken(linh);
    const { page } = await sessions.open(linh);
    const sessionId = await startPlanThroughForm(page, { agent: true, date });

    const mark = await markEvidence();
    await scripted(
      toolRoundTurn(["traveler-1"]),
      proposalTurn({ date, places: FREE_PLACES.slice(0, 7) }),
      // A generation that no refused confirmation may ever ask for.
      draftTurn(date),
    );
    await page
      .getByRole("button", { name: "Tìm địa điểm", exact: true })
      .click();
    const { run } = await waitForRunToSettle(sessionId);
    expect(`${run.state}/${run.outcome}`).toBe("failed/candidateShortfall");

    const proposal = await readProposal(token, sessionId, run.runId);
    await attachProposal(proposal);
    expect(proposal.kind).toBe("partial");
    expect(proposal.selection).toBeNull();
    expect(proposal.release.version).not.toBe(journeyRelease().version);
    expect(proposal.candidates.length).toBeLessThanOrEqual(7);
    for (const { place } of proposal.candidates) {
      expect(place.available, `${place.placeId} is in the release`).toBe(true);
    }

    const { outcome } = await readRun(token, sessionId, run.runId);
    await page.goto(`/plans/${sessionId}/agent`);
    await expect(
      page
        .getByRole("list", { name: "Địa điểm đề xuất" })
        .locator(":scope > li"),
    ).toHaveCount(proposal.candidates.length);
    await expect(
      page.getByRole("heading", { name: "Chưa đủ địa điểm để tạo lịch" }),
    ).toBeVisible();
    await expect(page.getByText(outcome!.message)).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Xác nhận và tạo lịch" }),
    ).toHaveCount(0);

    const before = (await getPlanningSessionState(sessionId))!;
    const refused = await planningApi<{ type?: string }>(
      token,
      "POST",
      `/planning-sessions/${sessionId}/agent-runs/${run.runId}/confirmation`,
      { selectionRevision: 1 },
    );
    expect(refused.status).toBe(409);
    expect(refused.body.type).toBe(
      "urn:tripmind:problem:agent-selection-not-confirmable",
    );
    // The workers look for work every second.
    await new Promise((resolve) => setTimeout(resolve, 2_500));
    expect((await getPlanningSessionState(sessionId))!.runs).toEqual(
      before.runs,
    );
    const calls = await modelCallsSince(mark);
    expect(calls.map((call) => call.stage)).not.toContain("draft");
    if (!isRealModel) expect((await getModelState()).pending).toBe(1);
    await expectMeteredCallsMatchRun(mark, sessionId);
  });
});
