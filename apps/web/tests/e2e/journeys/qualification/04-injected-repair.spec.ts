import { expect, test } from "@playwright/test";
import {
  draftTurn,
  proposalTurn,
  toolRoundTurn,
} from "../support/agentHarness.js";
import { PLACES, startPlanThroughForm } from "../support/plannerPage.js";
import { tripDate } from "../support/planning.js";
import {
  allowStages,
  attachEvidence,
  expectCheckedEnd,
  expectCheckedProposal,
  expectMeteredCallsMatchRun,
  injectMalformedStopTime,
  isRealModel,
  markEvidence,
  modelCallsSince,
  readProposal,
  resetProvider,
  restoreRelease,
  resultPlaceIds,
  runEvidenceSince,
  scripted,
  syntheticName,
  waitForRunToEnd,
  waitForRunToSettle,
} from "../support/qualification.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);

test.describe("Qualification: repair after malformed output (FEAT-006-T13.2)", () => {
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

  test("T13.2-AC-05: after a malformed stop time the run repairs and keeps the pin and the removal", async () => {
    allowStages(2);
    const linh = await seedAccount(syntheticName("Linh"));
    const token = await apiAccessToken(linh);
    const { page } = await sessions.open(linh);
    const sessionId = await startPlanThroughForm(page, { agent: true, date });

    const mark = await markEvidence();
    await scripted(toolRoundTurn(["traveler-1"]), proposalTurn({ date }));
    await page
      .getByRole("button", { name: "Tìm địa điểm", exact: true })
      .click();
    const settled = await waitForRunToSettle(sessionId);
    expect(settled.run.state).toBe("awaiting_confirmation");
    const runId = settled.run.runId;
    const proposal = await readProposal(token, sessionId, runId);
    await expectCheckedProposal(proposal, [linh.accountId], [date]);

    // The scripted draft visits the post office, so the journey pins it.
    const places = proposal.candidates.map((candidate) => candidate.place);
    const pin = isRealModel
      ? places[0]!
      : places.find((place) => place.placeId === PLACES.postOffice.id)!;
    const removal = [...places]
      .reverse()
      .find((place) => place.placeId !== pin.placeId)!;
    await page.goto(`/plans/${sessionId}/agent`);
    await page.getByRole("button", { name: `Ghim ${pin.nameVi}` }).click();
    await expect(page.getByText("Đã ghim (1)")).toBeVisible();
    await page.getByRole("button", { name: `Loại ${removal.nameVi}` }).click();
    await expect(page.getByText("Đã loại (1)")).toBeVisible();

    await injectMalformedStopTime(date, pin.placeId, draftTurn(date));
    await page.getByRole("button", { name: "Xác nhận và tạo lịch" }).click();
    const { run } = await waitForRunToEnd(sessionId);
    expect(run.repairRounds).toBeGreaterThanOrEqual(1);

    // The malformed answer came first, and the repair asked the provider.
    const draftCalls = (await modelCallsSince(mark)).filter(
      (call) => call.stage === "draft",
    );
    expect(draftCalls.length).toBeGreaterThanOrEqual(2);
    if (isRealModel) {
      expect(draftCalls[0]!.outcome).toBe("injected");
      expect(draftCalls[1]!.outcome).toBe("sent");
    }

    const evidence = await runEvidenceSince(mark);
    const result = await expectCheckedEnd(
      page,
      token,
      sessionId,
      run,
      evidence,
    );
    await attachEvidence("repaired result", {
      state: run.state,
      outcome: run.outcome,
      toolAttempts: run.toolAttempts,
      repairRounds: run.repairRounds,
      processingMs: run.processingMs,
      pin: pin.placeId,
      removal: removal.placeId,
      places: resultPlaceIds(result),
      validation: result.validation,
    });
    expect(resultPlaceIds(result)).toContain(pin.placeId);
    expect(resultPlaceIds(result)).not.toContain(removal.placeId);
    await expectMeteredCallsMatchRun(mark, sessionId);
  });
});
