import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { installOsmTileStub, restoreHcmR1 } from "../support/journeyHarness.js";

test.describe("Place Discovery — Accessibility, Localization and Layout (FEAT-002-T07.6)", () => {
  test.beforeEach(async ({ page }) => {
    await restoreHcmR1();
    await installOsmTileStub(page);
  });

  for (const lang of ["vi", "en"] as const) {
    test(`T07.6-AC1: zero WCAG 2.2 AA axe violations on discovery routes (${lang})`, async ({
      page,
    }) => {
      for (const route of [
        `/places?lang=${lang}`,
        `/places/p002?lang=${lang}`,
        `/places/p999?lang=${lang}`,
        `/credits?lang=${lang}`,
      ]) {
        await page.goto(route);
        const results = await new AxeBuilder({ page })
          .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
          .analyze();
        expect(results.violations, `axe violations on ${route}`).toEqual([]);
      }
    });
  }

  test("T07.6-AC2: no horizontal overflow across required viewport widths", async ({
    page,
  }) => {
    for (const width of [320, 390, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      for (const route of ["/places", "/places/p002", "/credits"]) {
        await page.goto(route);
        const overflow = await page.evaluate(
          () => document.documentElement.scrollWidth > window.innerWidth,
        );
        expect(overflow, `overflow at ${width}px on ${route}`).toBe(false);
      }
    }
  });

  test("T07.6-AC3: mobile filter dialog returns focus to Filters on Escape", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await page.goto("/places?lang=en");

    const filtersButton = page.getByRole("button", {
      name: /Filters|Bộ lọc/i,
    });
    await filtersButton.click();
    await expect(page.getByRole("dialog")).toBeVisible();

    await page.keyboard.press("Escape");
    await expect(page.getByRole("dialog")).toBeHidden();
    await expect(filtersButton).toBeFocused();
  });
});
