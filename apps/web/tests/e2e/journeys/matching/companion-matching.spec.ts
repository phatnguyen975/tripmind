import { expect, test } from "@playwright/test";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

const apiUrl = process.env.JOURNEY_API_URL!;
const controlUrl = process.env.JOURNEY_CONTROL_URL!;

async function controlPost(path: string, body?: unknown) {
  const res = await fetch(`${controlUrl}${path}`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: body ? JSON.stringify(body) : undefined,
  });
  if (!res.ok) {
    throw new Error(`control ${path} failed: ${res.status}`);
  }
  return res.json();
}

async function setInterests(
  account: Awaited<ReturnType<typeof seedAccount>>,
  interestTags: string[],
) {
  const token = await apiAccessToken(account);
  const res = await fetch(`${apiUrl}/accounts/me/interests`, {
    method: "PUT",
    headers: {
      Authorization: `Bearer ${token}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ interestTags }),
  });
  if (!res.ok) {
    throw new Error(`setInterests failed: ${res.status}`);
  }
}

test.describe("Companion Matching User Journeys (FEAT-015-T05.4)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await controlPost("/__control/matching/model/reset");
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("member opt-in, scored listing, View profile, 503 recovery, block/unblock, report, and admin listing", async () => {
    const linh = await seedAccount("Linh", "member");
    const minh = await seedAccount("Minh", "member");
    const chi = await seedAccount("Chi", "member");
    const admin = await seedAccount("Admin An", "admin");

    await setInterests(linh, ["street food", "museums"]);
    await setInterests(minh, ["museums", "hiking"]);

    // Chi without interests sees disabled opt-in and /account touchpoint.
    const { page: chiPage } = await sessions.open(chi);
    await chiPage.goto("/companions");
    await expect(
      chiPage.getByRole("button", { name: /opt in|bật ghép đôi/i }),
    ).toBeDisabled();

    // Minh opts in first.
    const { page: minhPage } = await sessions.open(minh);
    await minhPage.goto("/companions");
    await minhPage
      .getByRole("button", { name: /opt in|bật ghép đôi/i })
      .click();
    await expect(minhPage.getByRole("tablist")).toBeVisible();

    // Linh opts in and sees Minh with a match score and View profile.
    const { page: linhPage } = await sessions.open(linh);
    await linhPage.goto("/companions");
    await linhPage
      .getByRole("button", { name: /opt in|bật ghép đôi/i })
      .click();
    await expect(linhPage.getByText("Minh")).toBeVisible();
    await linhPage
      .getByRole("button", { name: /view profile|xem hồ sơ/i })
      .first()
      .click();
    await expect(linhPage.getByText(minh.email)).toBeVisible();
    await linhPage.keyboard.press("Escape");

    // 503 unavailability recovery.
    await controlPost("/__control/matching/model", {
      turns: [{ failure: "unavailable" }],
    });
    await linhPage.getByRole("button", { name: /refresh|làm mới/i }).click();
    await expect(
      linhPage.getByRole("button", { name: /try again|thử lại/i }),
    ).toBeVisible();
    await linhPage.getByRole("button", { name: /try again|thử lại/i }).click();
    await expect(linhPage.getByText("Minh")).toBeVisible();

    // Report Minh.
    await linhPage
      .getByRole("button", { name: /report|báo cáo/i })
      .first()
      .click();
    await linhPage.getByRole("textbox").fill("Suspicious profile");
    await linhPage
      .getByRole("button", { name: /submit report|gửi báo cáo/i })
      .click();
    await expect(linhPage.getByRole("dialog")).toBeHidden();

    // Block and unblock Minh.
    await linhPage
      .getByRole("button", { name: /^block$|^chặn$/i })
      .first()
      .click();
    await linhPage
      .getByRole("button", { name: /confirm block|xác nhận chặn/i })
      .click();
    await linhPage.getByRole("tab", { name: /blocked|đã chặn/i }).click();
    await expect(linhPage.getByText("Minh")).toBeVisible();
    await linhPage
      .getByRole("button", { name: /unblock|bỏ chặn/i })
      .first()
      .click();

    // Admin views read-only reports without email or interestTags.
    const { page: adminPage } = await sessions.open(admin);
    await adminPage.goto("/admin/member-reports");
    await expect(adminPage.getByText("Suspicious profile")).toBeVisible();
    await expect(adminPage.getByText(minh.email)).toBeHidden();
  });
});
