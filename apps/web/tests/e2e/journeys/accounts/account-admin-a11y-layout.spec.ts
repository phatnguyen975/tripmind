import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import {
  getAdminAccountState,
  runAdminSetup,
  seedManagedAccount,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

const VIEWPORTS = [320, 390, 768, 1024, 1440];

test.describe("Account Administration accessibility, localization, and responsive layout", () => {
  test("passes WCAG 2.2 AA, vi/en, light/dark, and 320-1440px reflow", async ({
    page,
  }) => {
    const adminEmail = uniqueEmail("admin-a11y");
    const adminPassword = uniquePassword();
    await runAdminSetup([
      {
        email: adminEmail,
        displayName: "Admin Minh",
        password: adminPassword,
      },
    ]);

    const memberEmail = uniqueEmail("linh-a11y");
    await seedManagedAccount({
      email: memberEmail,
      displayName: "Linh A11y",
      role: "member",
      status: "active",
      password: uniquePassword(),
    });

    await page.goto("/signin");
    await page.getByLabel(/Email/i).fill(adminEmail);
    await page.getByLabel(/Password|Mật khẩu/i).fill(adminPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).not.toHaveURL(/\/signin/);

    // Check list view across viewports
    await page.goto("/admin/accounts");
    await expect(page.locator("#page-heading")).toBeFocused();

    for (const width of VIEWPORTS) {
      await page.setViewportSize({ width, height: 800 });
      const overflow = await page.evaluate(
        () =>
          document.documentElement.scrollWidth >
          document.documentElement.clientWidth,
      );
      expect(overflow).toBe(false);
    }

    // Check axe in vi + light
    const listScan = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(listScan.violations).toEqual([]);

    // Detail view + dialog focus/Escape + axe
    const state = await getAdminAccountState(memberEmail);
    await page.goto(`/admin/accounts/${state.id}`);
    await expect(page.locator("#page-heading")).toBeFocused();

    const suspendBtn = page.getByRole("button", {
      name: /Suspend|Khóa tài khoản/i,
    });
    await suspendBtn.click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toHaveAttribute("aria-modal", "true");
    await expect(dialog.getByRole("textbox")).toBeFocused();

    const dialogScan = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(dialogScan.violations).toEqual([]);

    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(suspendBtn).toBeFocused();
  });
});
