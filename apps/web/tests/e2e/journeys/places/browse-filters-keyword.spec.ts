import { expect, test } from "@playwright/test";
import { restoreHcmR1 } from "../support/journeyHarness.js";

test.describe("Place Discovery — Browse, Filters and Keyword Search (FEAT-002-T07.3)", () => {
  test.beforeEach(async () => {
    await restoreHcmR1();
  });

  test("T07.3-AC1: browses all 150 places in hcm-r1 without signing in", async ({
    page,
  }) => {
    await page.goto("/places?lang=en");
    await expect(page.getByText("hcm-r1")).toBeVisible();

    const showMore = page.getByRole("button", {
      name: /Show more|Xem thêm/i,
    });
    while (await showMore.isVisible()) {
      await showMore.click();
      await page.waitForTimeout(150);
    }

    const cards = page.locator('main a[href^="/places/"]');
    await expect(cards).toHaveCount(150);
  });

  test("T07.3-AC2: combines type, district, price levels and opening time and persists on reload", async ({
    page,
  }) => {
    await page.goto(
      "/places?lang=en&type=museum&district=Qu%E1%BA%ADn+1&priceLevel=1&priceLevel=2&weekday=mon&time=10%3A00",
    );

    const cards = page.locator('main a[href^="/places/"]');
    await expect(cards).toHaveCount(2);
    await expect(page.locator('a[href^="/places/p003"]')).toBeVisible();
    await expect(page.locator('a[href^="/places/p004"]')).toBeVisible();

    await page.reload();
    await expect(cards).toHaveCount(2);
    await expect(page.locator('a[href^="/places/p003"]')).toBeVisible();
    await expect(page.locator('a[href^="/places/p004"]')).toBeVisible();
  });

  test("T07.3-AC3: searches by diacritic-insensitive keyword", async ({
    page,
  }) => {
    await page.goto("/places?lang=en");
    const searchInput = page.getByRole("searchbox");
    await searchInput.fill("ben thanh");
    await searchInput.press("Enter");

    await expect(page.locator('a[href^="/places/p079"]')).toBeVisible();
    await expect(page.locator('a[href^="/places/p080"]')).toBeVisible();
    await expect(page.locator('a[href^="/places/p043"]')).toHaveCount(0);
  });
});
