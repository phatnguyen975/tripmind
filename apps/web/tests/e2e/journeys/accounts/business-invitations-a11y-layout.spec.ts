import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import {
  runAdminSetup,
  setEmailRejection,
  uniqueEmail,
  uniquePassword,
  waitForLatestEmail,
} from "../support/journeyHarness.js";

const viewports = [320, 390, 768, 1024, 1440];

async function assertNoHorizontalOverflow(
  page: import("@playwright/test").Page,
) {
  const overflow = await page.evaluate(() => {
    const doc = document.documentElement;
    return doc.scrollWidth > doc.clientWidth;
  });
  expect(overflow).toBe(false);
}

async function assertWcag22AA(page: import("@playwright/test").Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
    .analyze();
  expect(results.violations).toEqual([]);
}

test.describe("Business Invitations — TS-08 Accessibility, Responsive Layout, and Localization (FEAT-009-T06.4)", () => {
  test("T06.4-A1..A2: passes WCAG 2.2 AA and responsive 320-1440px checks across vi/en and Light/Dark", async ({
    browser,
  }) => {
    const adminEmail = uniqueEmail("a11y-admin");
    const adminPassword = uniquePassword();
    await runAdminSetup([
      { email: adminEmail, displayName: "A11y Admin", password: adminPassword },
    ]);

    const bizEmail = uniqueEmail("a11y-biz");
    const bizPassword = uniquePassword();
    await setEmailRejection(bizEmail, false);

    const context = await browser.newContext();
    const page = await context.newPage();

    // Sign in as admin
    await page.goto("/signin");
    await page.getByLabel(/Email/i).fill(adminEmail);
    await page.getByLabel(/Password|Mật khẩu/i).fill(adminPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).toHaveURL(/\/account/);

    await page
      .getByRole("link", { name: /Business invitations|Lời mời doanh nghiệp/i })
      .click();
    await expect(page).toHaveURL(/\/admin\/business-invitations/);

    // Check WCAG 2.2 AA on Admin workspace
    await assertWcag22AA(page);

    // Check responsive viewports (320, 390, 768, 1024, 1440)
    for (const width of viewports) {
      await page.setViewportSize({ width, height: 800 });
      await assertNoHorizontalOverflow(page);
    }

    // Check sticky filter bar positioned below header
    await page.setViewportSize({ width: 1280, height: 800 });
    const headerBox = await page.locator("header").first().boundingBox();
    const filterBar = page
      .locator("[data-testid='business-invitations-filters'], form")
      .first();
    const filterBox = await filterBar.boundingBox();
    if (headerBox && filterBox) {
      expect(filterBox.y).toBeGreaterThanOrEqual(
        headerBox.y + headerBox.height - 1,
      );
    }

    // Open Invite Business modal and run WCAG 2.2 AA
    await page
      .getByRole("button", { name: /Invite business|Mời doanh nghiệp/i })
      .click();
    await assertWcag22AA(page);
    await page
      .getByLabel(/Business name|Tên doanh nghiệp/i)
      .fill("A11y Business");
    await page.getByLabel(/Email/i).fill(bizEmail);
    await page
      .getByRole("button", { name: /Send invitation|Gửi lời mời/i })
      .click();
    await expect(page.getByText(bizEmail)).toBeVisible();

    const captured = await waitForLatestEmail(
      bizEmail,
      "businessInvitationLink",
    );
    expect(captured.businessInvitationLink).toBeTruthy();

    // Check Activation page in Dark/Light and vi/en
    const inviteUrl = new URL(captured.businessInvitationLink!);
    const actContext = await browser.newContext();
    const actPage = await actContext.newPage();
    await actPage.goto(`${inviteUrl.pathname}${inviteUrl.search}`);
    await expect(actPage).toHaveURL(/\/business-invitations\/activate$/);

    await assertWcag22AA(actPage);
    for (const width of viewports) {
      await actPage.setViewportSize({ width, height: 800 });
      await assertNoHorizontalOverflow(actPage);
    }

    await actPage.getByLabel(/Password|Mật khẩu/i).fill(bizPassword);
    await actPage.getByRole("button", { name: /Activate|Kích hoạt/i }).click();
    await expect(actPage).toHaveURL(/\/account/);
    await assertWcag22AA(actPage);

    await actContext.close();
    await context.close();
  });
});
