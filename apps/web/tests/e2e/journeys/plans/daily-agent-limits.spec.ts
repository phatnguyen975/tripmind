import { expect, test, type Page } from "@playwright/test";
import {
  advanceBackendClock,
  draftTurn,
  FREE_PLACES,
  openAgentSession,
  proposalTurn,
  queueModelTurns,
  resetBackendClock,
  resetModel,
  setBackendClock,
  toolRoundTurn,
  waitForRunState,
} from "../support/agentHarness.js";
import { startPlanThroughForm } from "../support/plannerPage.js";
import { individualStartBody, tripDate } from "../support/planning.js";
import {
  apiAccessToken,
  groupsApi,
  prepareGroup,
  seedAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);

function queueQuickIndividualRun(travelers = ["traveler-1"]) {
  return queueModelTurns(
    toolRoundTurn(travelers),
    proposalTurn({
      date,
      travelers,
      places: FREE_PLACES.slice(0, 6),
    }),
    draftTurn(date, travelers),
  );
}

async function signIn(page: Page, email: string, password: string) {
  await page.goto("/signin");
  await page.getByLabel(/Email/i).fill(email);
  await page
    .getByRole("textbox", { name: /Mật khẩu|Password/i })
    .fill(password);
  await page.getByRole("button", { name: /Đăng nhập|Sign in/i }).click();
  await expect(page).not.toHaveURL(/\/signin/);
}

test.describe("FEAT-008 NFR-003 daily agent mode usage limits", () => {
  test.afterEach(async () => {
    await resetBackendClock();
    await resetModel();
  });

  test("administrator changes a limit and views its history, while member and business accounts are denied", async ({
    browser,
    page,
  }) => {
    const admin = await seedAccount("Quota Admin", "admin");
    const member = await seedAccount("Quota Member", "member");
    const business = await seedAccount("Quota Business", "business");

    await signIn(page, admin.email, admin.password);
    await page.goto("/admin/agent-limits");

    const individualCard = page.getByRole("region", {
      name: /Cá nhân|Individual/i,
    });
    const individualInput = individualCard.getByRole("textbox");
    await expect(individualInput).toBeVisible();
    await individualInput.fill("2");
    await individualCard.getByRole("button", { name: /Lưu|Save/i }).click();

    await expect(individualCard.getByRole("status")).toContainText(/5\s*→\s*2/);
    await expect(page.getByRole("cell", { name: /5\s*→\s*2/ })).toBeVisible();

    // Member and business accounts are denied /admin/agent-limits.
    const memberCtx = await browser.newContext();
    const memberPage = await memberCtx.newPage();
    await signIn(memberPage, member.email, member.password);
    await memberPage.goto("/admin/agent-limits");
    await expect(
      memberPage.getByRole("heading", {
        name: /Cần quyền quản trị|Administrator access required/i,
      }),
    ).toBeVisible();
    await memberCtx.close();

    const businessCtx = await browser.newContext();
    const businessPage = await businessCtx.newPage();
    await signIn(businessPage, business.email, business.password);
    await businessPage.goto("/admin/agent-limits");
    await expect(
      businessPage.getByRole("heading", {
        name: /Cần quyền quản trị|Administrator access required/i,
      }),
    ).toBeVisible();
    await businessCtx.close();
  });

  test("creator exhausts individual allowance, sees reset time and Manual Mode, and recovers after midnight", async ({
    page,
  }) => {
    const admin = await seedAccount("Reset Admin", "admin");
    const creator = await seedAccount("Reset Creator", "member");

    // Set individual limit to 1 so exhaustion happens in a single run.
    await signIn(page, admin.email, admin.password);
    await page.goto("/admin/agent-limits");
    const individualCard = page.getByRole("region", {
      name: /Cá nhân|Individual/i,
    });
    await individualCard.getByRole("textbox").fill("1");
    await individualCard.getByRole("button", { name: /Lưu|Save/i }).click();
    await expect(individualCard.getByRole("status")).toContainText(/→\s*1/);

    // Set backend clock just before today's Asia/Ho_Chi_Minh midnight (16:59:30Z).
    const todayIso = new Date().toISOString().slice(0, 10);
    await setBackendClock(`${todayIso}T16:59:30Z`);

    const memberCtx = await page.context().browser()!.newContext();
    const memberPage = await memberCtx.newPage();
    await signIn(memberPage, creator.email, creator.password);

    const creatorToken = await apiAccessToken(creator);
    const sessionId = await openAgentSession(
      creatorToken,
      individualStartBody(date),
    );
    await memberPage.goto(`/plans/${sessionId}`);
    await expect(memberPage.getByText(/Còn 1 trong 1|1 of 1/i)).toBeVisible();

    const startButton = memberPage.getByRole("button", {
      name: /^Tìm địa điểm|^Find places|^Tìm đề xuất mới|^Find new proposals|^Thử lại|^Retry/i,
    });
    await queueQuickIndividualRun();
    await startButton.click();
    await waitForRunState(sessionId, "failed/invalidModelOutput");

    // Reload to inspect exhausted state with reset time and Manual Mode still available.
    await memberPage.reload();
    await expect(
      memberPage.getByText(/Hết lượt hôm nay|Used up today/i),
    ).toBeVisible();
    await expect(memberPage.getByText(/00:00/).first()).toBeVisible();
    await expect(startButton).toBeDisabled();
    await expect(
      memberPage.getByRole("link", { name: /thủ công|Manual/i }),
    ).toBeVisible();

    // Advance backend clock across midnight into the next Ho Chi Minh City day.
    await advanceBackendClock(86_400);
    await memberPage.getByRole("button", { name: /Làm mới|Refresh/i }).click();

    await expect(memberPage.getByText(/Còn 1 trong 1|1 of 1/i)).toBeVisible();
    await expect(startButton).toBeEnabled();

    await memberCtx.close();
  });

  test("two members share one group allowance independently of their individual allowances", async ({
    browser,
    page,
  }) => {
    const admin = await seedAccount("Group Quota Admin", "admin");
    await signIn(page, admin.email, admin.password);
    await page.goto("/admin/agent-limits");
    const groupCard = page.getByRole("region", {
      name: /Nhóm|Group/i,
    });
    await groupCard.getByRole("textbox").fill("1");
    await groupCard.getByRole("button", { name: /Lưu|Save/i }).click();
    await expect(groupCard.getByRole("status")).toContainText(/→\s*1/);

    const owner = await seedAccount("Group Owner", "member");
    const peer = await seedAccount("Group Peer", "member");
    const { groupId, tokens } = await prepareGroup(
      "Shared Quota Group",
      owner,
      [peer],
    );
    const ownerToken = tokens.get(owner.accountId)!;
    const peerToken = tokens.get(peer.accountId)!;
    await groupsApi(ownerToken, "PATCH", `/groups/${groupId}`, {
      groupBudgetVnd: 3_000_000,
    });

    // Owner starts a group run and consumes the 1 shared group run.
    const ownerCtx = await browser.newContext();
    const ownerPage = await ownerCtx.newPage();
    await signIn(ownerPage, owner.email, owner.password);
    const ownerSession = await startPlanThroughForm(ownerPage, {
      agent: true,
      groupName: "Shared Quota Group",
      date,
    });
    await queueQuickIndividualRun(["traveler-1", "traveler-2"]);
    await ownerPage
      .getByRole("button", { name: /^Tìm địa điểm|^Find places/i })
      .click();
    await waitForRunState(ownerSession, "failed/invalidModelOutput");
    await ownerCtx.close();

    // Peer sees the shared group allowance is exhausted, while their individual allowance remains intact.
    const peerCtx = await browser.newContext();
    const peerPage = await peerCtx.newPage();
    await signIn(peerPage, peer.email, peer.password);
    await startPlanThroughForm(peerPage, {
      agent: true,
      groupName: "Shared Quota Group",
      date,
    });
    await expect(
      peerPage.getByText(/Hết lượt hôm nay|Used up today/i),
    ).toBeVisible();
    await expect(
      peerPage.getByRole("button", { name: /^Tìm địa điểm|^Find places/i }),
    ).toBeDisabled();

    const peerIndividualSession = await openAgentSession(
      peerToken,
      individualStartBody(date),
    );
    await peerPage.goto(`/plans/${peerIndividualSession}`);
    await expect(
      peerPage.getByRole("button", { name: /^Tìm địa điểm|^Find places/i }),
    ).toBeEnabled();
    await peerCtx.close();
  });
});
