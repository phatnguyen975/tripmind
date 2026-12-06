import { expect, test } from "@playwright/test";
import { checkDbAccount, getJourneyEnv } from "../support/journeyHarness.js";
import {
  apiAccessToken,
  backendLogCursor,
  MemberSessions,
  readBackendLogsSince,
  readGroupState,
  seedAccount,
  setAccountStatus,
} from "../support/travelGroups.js";

test.describe("Travel Groups journey harness readiness (FEAT-003-T09.1)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T09.1-AC-01 & AC-02: serves Travel Groups from PostgreSQL 18 and returns the persisted group state", async () => {
    const linh = await seedAccount("Linh");
    const { page } = await sessions.open(linh);

    await page.goto("/groups");
    await page.getByRole("button", { name: "Tạo nhóm" }).click();
    const dialog = page.getByRole("dialog", { name: "Tạo nhóm" });
    await dialog
      .getByRole("textbox", { name: "Tên nhóm" })
      .fill("  Saigon Weekend  ");
    await dialog.getByRole("button", { name: "Tạo nhóm" }).click();
    await expect(page).toHaveURL(/\/groups\/[0-9a-f-]{36}$/);
    await expect(
      page.getByRole("heading", { name: "Saigon Weekend" }),
    ).toBeVisible();
    const groupId = page.url().split("/").pop() ?? "";

    const state = await readGroupState(groupId);
    expect(state.status).toBe(200);
    expect(state.body).toMatchObject({
      groupId,
      name: "Saigon Weekend",
      organizerAccountId: linh.accountId,
      budgetVnd: null,
      members: [
        { accountId: linh.accountId, email: linh.email, personalCapVnd: null },
      ],
      invitations: [],
    });

    const missing = await readGroupState(crypto.randomUUID());
    expect(missing.status).toBe(404);
  });

  test("T09.1-AC-02: seeds business and administrator accounts and suspends an existing member session", async () => {
    const business = await seedAccount("Bao Business", "business");
    const admin = await seedAccount("An Admin", "admin");
    expect((await checkDbAccount(business.email)).role).toBe("business");
    expect((await checkDbAccount(admin.email)).role).toBe("admin");

    const minh = await seedAccount("Minh");
    const token = await apiAccessToken(minh);
    const { apiUrl } = getJourneyEnv();
    const listGroups = () =>
      fetch(`${apiUrl}/groups`, {
        headers: { Authorization: `Bearer ${token}` },
      });
    expect((await listGroups()).status).toBe(200);

    const suspended = await setAccountStatus(minh.email, "suspended");
    expect(suspended.status).toBe(200);
    expect((await checkDbAccount(minh.email)).status).toBe("suspended");
    const denied = await listGroups();
    expect(denied.status).toBe(403);
    expect(((await denied.json()) as { type: string }).type).toMatch(
      /access-denied$/,
    );

    const reactivated = await setAccountStatus(minh.email, "active");
    expect(reactivated.status).toBe(200);
    expect((await listGroups()).status).toBe(200);
  });

  test("T09.1-AC-03: drives several members in separate browser sessions", async () => {
    const linh = await seedAccount("Linh");
    const minh = await seedAccount("Minh");
    const linhSession = await sessions.open(linh);
    const minhSession = await sessions.open(minh, { locale: "en-US" });

    expect(linhSession.context).not.toBe(minhSession.context);
    for (const { page, account } of [linhSession, minhSession]) {
      await page.goto("/account");
      await expect(
        page.getByRole("main").getByText(account.displayName).first(),
      ).toBeVisible();
    }
    await expect(
      linhSession.page.getByRole("main").getByText("Minh"),
    ).toHaveCount(0);
  });

  test("T09.1-AC-04: exposes only the backend log written after a cursor", async () => {
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const cursor = await backendLogCursor();
    expect(Number.isInteger(cursor)).toBe(true);

    const { apiUrl } = getJourneyEnv();
    await fetch(`${apiUrl}/groups?limit=7`, {
      headers: { Authorization: `Bearer ${token}` },
    });
    const logs = await readBackendLogsSince(cursor);
    expect(logs).toContain("/groups");
    expect(logs).not.toContain(linh.password);
    expect(logs).not.toContain(token);
  });
});
