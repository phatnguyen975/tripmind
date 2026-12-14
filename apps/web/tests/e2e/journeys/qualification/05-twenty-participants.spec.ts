import { expect, test } from "@playwright/test";
import { proposalTurn, toolRoundTurn } from "../support/agentHarness.js";
import { getPlanningSessionState } from "../support/journeyHarness.js";
import { startPlanThroughForm } from "../support/plannerPage.js";
import { tripDate } from "../support/planning.js";
import {
  allowStages,
  attachEvidence,
  attachProposal,
  expectCheckedProposal,
  expectMeteredCallsMatchRun,
  expectProposalShown,
  expectRequestsHoldNoPersonalData,
  markEvidence,
  readProposal,
  resetProvider,
  restoreRelease,
  scripted,
  seedGroup,
  waitForRunToSettle,
} from "../support/qualification.js";
import { MemberSessions } from "../support/travelGroups.js";

const date = tripDate(3);

test.describe("Qualification: a group of twenty (FEAT-006-T13.2)", () => {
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

  test("T13.2-AC-04: twenty participants get a proposal within the allowance, and no request names them", async () => {
    allowStages(1);
    test.slow();
    const { groupName, members, tokens } = await seedGroup(20);
    const linh = members[0]!;
    const { page } = await sessions.open(linh);
    const sessionId = await startPlanThroughForm(page, {
      agent: true,
      groupName,
      date,
    });
    const opened = (await getPlanningSessionState(sessionId))!;
    expect(opened.session.request.participantIds as string[]).toHaveLength(20);

    const mark = await markEvidence();
    const travelers = members.map((_, i) => `traveler-${i + 1}`);
    await scripted(toolRoundTurn(travelers), proposalTurn({ date, travelers }));
    await page
      .getByRole("button", { name: "Tìm địa điểm", exact: true })
      .click();
    const { run } = await waitForRunToSettle(sessionId);
    await attachEvidence("run", run);
    expect(run.state).toBe("awaiting_confirmation");
    expect(run.toolAttempts).toBeLessThanOrEqual(12);

    const token = tokens.get(linh.accountId)!;
    const proposal = await readProposal(token, sessionId, run.runId);
    await attachProposal(proposal);
    await expectCheckedProposal(
      proposal,
      members.map((member) => member.accountId),
      [date],
    );
    await expectProposalShown(page, sessionId, proposal.candidates.length);

    await expectRequestsHoldNoPersonalData(mark, members, [...tokens.values()]);
    await expectMeteredCallsMatchRun(mark, sessionId);
  });
});
