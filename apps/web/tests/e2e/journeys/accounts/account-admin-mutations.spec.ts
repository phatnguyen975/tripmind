import { expect, test } from "@playwright/test";
import {
  getAdminAccountState,
  runAdminSetup,
  seedManagedAccount,
  setEmailRejection,
  uniqueEmail,
  uniquePassword,
  waitForEmailCount,
} from "../support/journeyHarness.js";

test.describe("Account Administration suspension and reactivation journeys", () => {
  test("admin suspends and reactivates member and pending business with email and state checks", async ({
    browser,
    page,
  }) => {
    const adminEmail = uniqueEmail("admin-mut");
    const adminPassword = uniquePassword();
    await runAdminSetup([
      {
        email: adminEmail,
        displayName: "Admin Minh",
        password: adminPassword,
      },
    ]);

    const memberEmail = uniqueEmail("linh-mut");
    const memberPassword = uniquePassword();
    await seedManagedAccount({
      email: memberEmail,
      displayName: "Linh Tran",
      role: "member",
      status: "active",
      password: memberPassword,
      googleSub: `google-mut-${Date.now()}`,
      interestTags: ["coffee"],
      personalCapVnd: 1_500_000,
    });

    const bizEmail = uniqueEmail("saigon-mut");
    await seedManagedAccount({
      email: bizEmail,
      displayName: "Saigon Craft",
      role: "business",
      status: "pending_activation",
      openBusinessInvitation: true,
    });

    // Member signs in on a separate browser context
    const memberCtx = await browser.newContext();
    const memberPage = await memberCtx.newPage();
    await memberPage.goto("/signin");
    await memberPage.getByLabel(/Email/i).fill(memberEmail);
    await memberPage.getByLabel(/Password|Mật khẩu/i).fill(memberPassword);
    await memberPage
      .getByRole("button", { name: /Sign in|Đăng nhập/i })
      .click();
    await expect(memberPage).not.toHaveURL(/\/signin/);

    // Admin signs in and opens Linh Tran detail
    await page.goto("/signin");
    await page.getByLabel(/Email/i).fill(adminEmail);
    await page.getByLabel(/Password|Mật khẩu/i).fill(adminPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).not.toHaveURL(/\/signin/);

    const memberStateBefore = await getAdminAccountState(memberEmail);
    await page.goto(`/admin/accounts/${memberStateBefore.id}`);

    // Validation: blank reason is blocked
    await page.getByRole("button", { name: /Suspend|Khóa tài khoản/i }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await dialog.getByRole("button", { name: /Confirm|Xác nhận/i }).click();
    await expect(dialog.getByRole("textbox")).toHaveAttribute(
      "aria-invalid",
      "true",
    );

    // Suspend with valid reason
    const reason = "Repeated spam reports verified by moderation";
    await dialog.getByRole("textbox").fill(reason);
    await dialog.getByRole("button", { name: /Confirm|Xác nhận/i }).click();
    await expect(dialog).toHaveCount(0);

    const suspendedMail = await waitForEmailCount(memberEmail, 1);
    expect(suspendedMail.lastBody).toContain(reason);

    const memberStateSuspended = await getAdminAccountState(memberEmail);
    expect(memberStateSuspended.status).toBe("suspended");
    expect(memberStateSuspended.activeRefreshGrantCount).toBe(0);
    expect(memberStateSuspended.personalCapVnd).toBe(1_500_000);
    expect(memberStateSuspended.interestTags).toEqual(["coffee"]);
    expect(memberStateSuspended.googleLinked).toBe(true);

    // Member's open session is rejected on next protected navigation/reload
    await memberPage.goto("/account");
    await memberPage.reload();
    await expect(memberPage).toHaveURL(/\/signin|\/account/);

    // Reactivate member
    await page.getByRole("button", { name: /Reactivate|Mở khóa/i }).click();
    const reactDialog = page.getByRole("dialog");
    await reactDialog.getByRole("textbox").fill("Appeal reviewed and approved");
    await reactDialog
      .getByRole("button", { name: /Confirm|Xác nhận/i })
      .click();
    await expect(reactDialog).toHaveCount(0);

    await waitForEmailCount(memberEmail, 2);
    const memberStateReactivated = await getAdminAccountState(memberEmail);
    expect(memberStateReactivated.status).toBe("active");

    // Suspend pending business with email failure
    await setEmailRejection(bizEmail, true);
    const bizStateBefore = await getAdminAccountState(bizEmail);
    await page.goto(`/admin/accounts/${bizStateBefore.id}`);
    await page.getByRole("button", { name: /Suspend|Khóa tài khoản/i }).click();
    const bizDialog = page.getByRole("dialog");
    await bizDialog
      .getByRole("textbox")
      .fill("Unverified business registration");
    await bizDialog.getByRole("button", { name: /Confirm|Xác nhận/i }).click();
    await expect(bizDialog).toHaveCount(0);

    const bizStateSuspended = await getAdminAccountState(bizEmail);
    expect(bizStateSuspended.status).toBe("suspended");
    expect(bizStateSuspended.openInvitationCount).toBe(0);
    expect(bizStateSuspended.statusActions?.[0]?.deliveryState).toBe("failed");

    await memberCtx.close();
  });
});
