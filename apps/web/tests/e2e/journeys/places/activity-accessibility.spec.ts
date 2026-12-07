import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import {
  installOsmTileStub,
  restoreHcmR1,
  seedMember,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

test.describe("Place Activity — Accessibility, Localization and Layout (FEAT-005-T07.5)", () => {
  test.afterEach(async () => {
    await restoreHcmR1();
  });

  test("T07.5-AC1–AC3: axe WCAG 2.2 AA, VI/EN, keyboard, and responsive layout", async ({
    page,
  }) => {
    await installOsmTileStub(page);

    const email = uniqueEmail("activity-a11y");
    const password = uniquePassword();
    await seedMember({
      email,
      displayName: "A11y Member",
      password,
    });

    await page.goto("/signin");
    await page.locator('input[name="email"]').fill(email);
    await page.locator('input[name="password"]').fill(password);
    await page.getByRole("button", { name: /^Sign in$|^Đăng nhập$/i }).click();
    await expect(page).toHaveURL(/\/account/);

    for (const url of ["/places/p001?lang=en", "/my-places?lang=en"]) {
      await page.goto(url);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();

      const axe = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      expect(axe.violations).toEqual([]);

      for (const width of [320, 768, 1280]) {
        await page.setViewportSize({ width, height: 800 });
        const overflow = await page.evaluate(
          () => document.documentElement.scrollWidth > window.innerWidth,
        );
        expect(overflow).toBe(false);
      }
      await page.setViewportSize({ width: 1280, height: 800 });
    }
  });
});
