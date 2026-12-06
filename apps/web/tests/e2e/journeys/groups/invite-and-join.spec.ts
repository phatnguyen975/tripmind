import { createHash } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  fillSignIn,
  MemberSessions,
  readGroupState,
  seedAccount,
  type GroupState,
} from "../support/travelGroups.js";

const DAY_MS = 86_400_000;

async function createGroup(page: Page, name: string): Promise<string> {
  await page.goto("/groups");
  await page.getByRole("button", { name: "Tạo nhóm" }).click();
  const dialog = page.getByRole("dialog", { name: "Tạo nhóm" });
  await dialog.getByRole("textbox", { name: "Tên nhóm" }).fill(name);
  await dialog.getByRole("button", { name: "Tạo nhóm" }).click();
  await expect(page).toHaveURL(/\/groups\/[0-9a-f-]{36}$/);
  return page.url().split("/").pop() ?? "";
}

async function groupState(groupId: string): Promise<GroupState> {
  const state = await readGroupState(groupId);
  expect(state.status).toBe(200);
  return state.body as GroupState;
}

test.describe("Create, invite, share and join across member sessions (FEAT-003-T09.3)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T09.3-AC-01: Linh creates a group as its organizer and only member", async () => {
    const linh = await seedAccount("Linh");
    const { page } = await sessions.open(linh);

    const groupId = await createGroup(page, "  Saigon Weekend  ");

    await expect(
      page.getByRole("heading", { level: 1, name: "Saigon Weekend" }),
    ).toBeVisible();
    await expect(page.getByText("1 thành viên", { exact: true })).toBeVisible();
    const limits = page.getByRole("region", { name: "Giới hạn chi tiêu" });
    await expect(limits.getByText("Chưa đặt")).toHaveCount(2);
    await expect(
      page.getByRole("region", { name: "Link mời" }).getByRole("button", {
        name: "Tạo link mời",
      }),
    ).toBeVisible();
    expect(await groupState(groupId)).toMatchObject({
      name: "Saigon Weekend",
      organizerAccountId: linh.accountId,
      budgetVnd: null,
      members: [{ accountId: linh.accountId, personalCapVnd: null }],
      invitations: [],
    });
  });

  test("T09.3-AC-02..AC-04: Linh shares a 7-day link that Minh and An join from their own sessions", async () => {
    const [linh, minh, an] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
    ]);
    const organizer = await sessions.open(linh, {
      permissions: ["clipboard-read", "clipboard-write"],
    });
    const groupId = await createGroup(organizer.page, "Saigon Weekend");

    // AC-02: issue with the preselected expiry and copy the link.
    const card = organizer.page.getByRole("region", { name: "Link mời" });
    await card.getByRole("button", { name: "Tạo link mời" }).click();
    const dialog = organizer.page.getByRole("dialog");
    await dialog.getByRole("button", { name: "Tạo link" }).click();
    await expect(
      dialog.getByRole("heading", { name: "Link mời đã sẵn sàng" }),
    ).toBeVisible();
    const link = await dialog
      .getByRole("textbox", { name: "Link mời" })
      .inputValue();
    expect(link).toMatch(/^http:\/\/127\.0\.0\.1:4173\/join#[A-Za-z0-9_-]+$/);
    await dialog.getByRole("button", { name: "Sao chép link" }).click();
    await expect(
      organizer.page.getByText("Đã sao chép link.").first(),
    ).toBeVisible();
    const copied = await organizer.page.evaluate(() =>
      navigator.clipboard.readText(),
    );
    expect(copied).toBe(link);
    await dialog.getByRole("button", { name: "Xong" }).click();
    await expect(
      card.getByText(/^Link đang hoạt động, hết hạn /),
    ).toBeVisible();

    const token = link.split("#")[1];
    const issued = await groupState(groupId);
    expect(issued.invitations).toHaveLength(1);
    const [invitation] = issued.invitations;
    expect(
      Date.parse(invitation.expiresAt) - Date.parse(invitation.createdAt),
    ).toBe(7 * DAY_MS);
    expect(invitation.tokenDigestHex).toBe(
      createHash("sha256").update(token).digest("hex"),
    );

    await organizer.page.reload();
    await expect(
      card.getByText(/^Link đang hoạt động, hết hạn /),
    ).toBeVisible();
    expect(await organizer.page.content()).not.toContain(token);

    // AC-03: Minh opens the copied link signed out, signs in and joins.
    const invitee = await sessions.openSignedOut();
    await invitee.page.goto(copied);
    await expect(
      invitee.page.getByRole("heading", {
        level: 1,
        name: "Đăng nhập để xem lời mời",
      }),
    ).toBeVisible();
    await expect(invitee.page.getByText("Saigon Weekend")).toHaveCount(0);
    await invitee.page
      .getByRole("main")
      .getByRole("link", { name: "Đăng nhập" })
      .click();
    await fillSignIn(invitee.page, minh);
    await expect(invitee.page).toHaveURL(/\/join$/);
    await expect(
      invitee.page.getByRole("heading", {
        level: 1,
        name: "Tham gia Saigon Weekend?",
      }),
    ).toBeVisible();
    await expect(
      invitee.page.getByText("Nhóm hiện có 1 thành viên."),
    ).toBeVisible();
    expect((await groupState(groupId)).members).toHaveLength(1);

    await invitee.page.getByRole("button", { name: "Tham gia nhóm" }).click();
    await expect(invitee.page).toHaveURL(new RegExp(`/groups/${groupId}$`));
    await expect(
      invitee.page.getByText("Bạn đã tham gia Saigon Weekend.").first(),
    ).toBeVisible();
    const afterMinh = await groupState(groupId);
    expect(afterMinh.members).toContainEqual({
      accountId: minh.accountId,
      email: minh.email,
      personalCapVnd: null,
    });

    // AC-04: An joins with the same link from a third session.
    const third = await sessions.open(an);
    await third.page.goto(copied);
    await expect(
      third.page.getByText("Nhóm hiện có 2 thành viên."),
    ).toBeVisible();
    await third.page.getByRole("button", { name: "Tham gia nhóm" }).click();
    await expect(third.page).toHaveURL(new RegExp(`/groups/${groupId}$`));

    await organizer.page.reload();
    const members = organizer.page
      .getByRole("heading", { level: 2, name: "Thành viên" })
      .locator("xpath=following-sibling::ul[1]")
      .getByRole("listitem");
    await expect(members).toHaveText([/^Linh/, /^Minh$/, /^An$/]);
    await expect(
      card.getByText(/^Link đang hoạt động, hết hạn /),
    ).toBeVisible();
    const joined = await groupState(groupId);
    expect(joined.members.map((m) => m.accountId)).toEqual([
      linh.accountId,
      minh.accountId,
      an.accountId,
    ]);
    expect(joined.invitations).toEqual([invitation]);
  });
});
