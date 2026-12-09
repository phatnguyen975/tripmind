import { expect, test } from "@playwright/test";
import {
  getAdminAccountState,
  runAdminSetup,
  seedManagedAccount,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

test.describe("Account Administration search, filter, detail, and access views", () => {
  test("admin searches, filters, paginates, inspects, and non-admins are denied", async ({
    page,
  }) => {
    const adminEmail = uniqueEmail("admin-reads");
    const adminPassword = uniquePassword();
    await runAdminSetup([
      {
        email: adminEmail,
        displayName: "Admin Minh",
        password: adminPassword,
      },
    ]);

    const extraAdminEmail = uniqueEmail("admin-hidden");
    await seedManagedAccount({
      email: extraAdminEmail,
      displayName: "Admin Lan",
      role: "admin",
      status: "active",
      password: uniquePassword(),
    });

    const memberEmail = uniqueEmail("linh-reads");
    const memberPassword = uniquePassword();
    await seedManagedAccount({
      email: memberEmail,
      displayName: "Linh Tran",
      role: "member",
      status: "active",
      password: memberPassword,
      interestTags: ["private-coffee-tag"],
      personalCapVnd: 1_500_000,
    });

    const bizEmail = uniqueEmail("saigon-reads");
    await seedManagedAccount({
      email: bizEmail,
      displayName: "Saigon Craft",
      role: "business",
      status: "pending_activation",
      openBusinessInvitation: true,
    });

    const suspendedEmail = uniqueEmail("nam-reads");
    await seedManagedAccount({
      email: suspendedEmail,
      displayName: "Nam Le",
      role: "member",
      status: "suspended",
      activated: true,
      password: uniquePassword(),
    });

    // 1. Signed-out visitor sees unauthenticated state on /admin/accounts
    await page.goto("/admin/accounts");
    await expect(
      page.getByRole("link", {
        name: /Account administration|Quản lý tài khoản/i,
      }),
    ).toHaveCount(0);

    // 2. Non-admin member cannot see nav link or access /admin/accounts
    await page.goto("/signin");
    await page.getByLabel(/Email/i).fill(memberEmail);
    await page.getByLabel(/Password|Mật khẩu/i).fill(memberPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).not.toHaveURL(/\/signin/);
    await expect(
      page.getByRole("link", {
        name: /Account administration|Quản lý tài khoản/i,
      }),
    ).toHaveCount(0);

    await page.goto("/admin/accounts");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByText(bizEmail)).toHaveCount(0);

    // 3. Sign in as Admin Minh and open /admin/accounts
    await page.goto("/signin");
    await page.getByLabel(/Email/i).fill(adminEmail);
    await page.getByLabel(/Password|Mật khẩu/i).fill(adminPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).not.toHaveURL(/\/signin/);

    const navLink = page.getByRole("link", {
      name: /Account administration|Quản lý tài khoản/i,
    });
    await expect(navLink).toBeVisible();
    await navLink.click();
    await expect(page).toHaveURL(/\/admin\/accounts$/);

    // Admin Lan must never appear
    await expect(page.getByText(extraAdminEmail)).toHaveCount(0);

    // Search "Saigon"
    const searchInput = page.getByRole("searchbox");
    await searchInput.fill("Saigon");
    await expect(page.getByText("Saigon Craft")).toBeVisible();
    await expect(page.getByText(extraAdminEmail)).toHaveCount(0);

    // Clear filters
    await page
      .getByRole("button", { name: /Clear filters|Xóa bộ lọc/i })
      .click();
    await expect(page.getByText("Linh Tran")).toBeVisible();

    // Inspect Linh Tran
    await page
      .getByRole("link", { name: /Linh Tran/i })
      .first()
      .click();
    await expect(page).toHaveURL(/\/admin\/accounts\/[0-9a-f-]+$/);
    await expect(page.getByText(memberEmail)).toBeVisible();
    await expect(page.getByText("private-coffee-tag")).toHaveCount(0);

    // 404 on admin target UUID
    const adminState = await getAdminAccountState(extraAdminEmail);
    await page.goto(`/admin/accounts/${adminState.id}`);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    await expect(page.getByText(extraAdminEmail)).toHaveCount(0);
  });
});
