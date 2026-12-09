import { expect, test } from "@playwright/test";
import {
  getAdminAccountState,
  readBackendLogs,
  runAdminSetup,
  seedManagedAccount,
  uniqueEmail,
  uniquePassword,
  waitForEmailCount,
} from "../support/journeyHarness.js";

test.describe("Account Administration confidentiality and telemetry redaction", () => {
  test("never exposes private interests, caps, hashes, provider subjects, or secrets", async ({
    page,
  }) => {
    const adminEmail = uniqueEmail("admin-conf");
    const adminPassword = uniquePassword();
    await runAdminSetup([
      {
        email: adminEmail,
        displayName: "Admin Minh",
        password: adminPassword,
      },
    ]);

    const memberEmail = uniqueEmail("linh-conf");
    const memberPassword = uniquePassword();
    const secretTag = `secret-interest-${Date.now()}`;
    const googleSub = `secret-google-sub-${Date.now()}`;

    await seedManagedAccount({
      email: memberEmail,
      displayName: "Linh Confidential",
      role: "member",
      status: "active",
      password: memberPassword,
      googleSub,
      interestTags: [secretTag],
      personalCapVnd: 1_500_000,
    });

    await page.goto("/signin");
    await page.getByLabel(/Email/i).fill(adminEmail);
    await page.getByLabel(/Password|Mật khẩu/i).fill(adminPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).not.toHaveURL(/\/signin/);

    const state = await getAdminAccountState(memberEmail);
    await page.goto(`/admin/accounts/${state.id}`);
    await expect(page.getByText(memberEmail)).toBeVisible();

    // Suspend and reactivate
    await page.getByRole("button", { name: /Suspend|Khóa tài khoản/i }).click();
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("textbox").fill("Confidentiality check");
    await dialog.getByRole("button", { name: /Confirm|Xác nhận/i }).click();
    await expect(dialog).toHaveCount(0);

    const email = await waitForEmailCount(memberEmail, 1);
    expect(email.lastBody).not.toContain(secretTag);
    expect(email.lastBody).not.toContain(googleSub);
    expect(email.lastBody).not.toContain("1500000");

    const pageText = await page.locator("body").innerText();
    expect(pageText).not.toContain(secretTag);
    expect(pageText).not.toContain(googleSub);
    expect(pageText).not.toContain("$argon2id$");

    const logs = await readBackendLogs();
    expect(logs).not.toContain(secretTag);
    expect(logs).not.toContain(googleSub);
    expect(logs).not.toContain("$argon2id$");
    expect(logs).not.toContain(memberPassword);
  });
});
