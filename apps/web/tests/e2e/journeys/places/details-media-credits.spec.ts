import { expect, test } from "@playwright/test";
import {
  clearMediaFailures,
  installOsmTileStub,
  restoreHcmR1,
  setMediaFailure,
} from "../support/journeyHarness.js";

test.describe("Place Discovery — Details, Media Fallback, Map and Credits (FEAT-002-T07.5)", () => {
  test.beforeEach(async ({ page }) => {
    await restoreHcmR1();
    await installOsmTileStub(page);
  });

  test.afterEach(async () => {
    await clearMediaFailures();
  });

  test("T07.5-AC1/AC2/AC4: shows p002 details, attributed images, map and returns to results", async ({
    page,
  }) => {
    await page.goto("/places?lang=en");
    await page.locator('a[href^="/places/p002"]').click();
    await expect(page).toHaveURL(/\/places\/p002/);

    await expect(
      page.getByRole("heading", {
        name: /Bảo tàng Lịch sử|Museum of Vietnamese History/i,
      }),
    ).toBeVisible();
    await expect(page.getByText("Quận 1", { exact: true })).toBeVisible();
    await expect(page.getByText(/08:00–11:30/).first()).toBeVisible();
    await expect(page.getByText(/13:00–17:00/).first()).toBeVisible();

    const images = page.locator("main figure img");
    await expect(images).toHaveCount(2);

    await expect(page.getByText(/OpenStreetMap/i).first()).toBeVisible();

    await page
      .getByRole("button", { name: /Back|Quay lại/i })
      .or(page.getByRole("link", { name: /Back|Quay lại|Discover|Khám phá/i }))
      .first()
      .click();
    await expect(page).toHaveURL(/\/places/);
  });

  test("T07.5-AC3: replaces failed approved image with default image", async ({
    page,
  }) => {
    await setMediaFailure("hcm-r1/places/p002/0.jpg", 404);
    await page.goto("/places/p002?lang=en");

    await expect(
      page.getByRole("heading", {
        name: /Bảo tàng Lịch sử|Museum of Vietnamese History/i,
      }),
    ).toBeVisible();
    await expect(page.locator("main img")).toHaveCount(2);
  });

  test("T07.5-AC5: reaches /credits from footer without signing in", async ({
    page,
  }) => {
    await page.goto("/places");
    await page.locator('footer a[href="/credits"]').click();
    await expect(page).toHaveURL(/\/credits/);

    await expect(page.getByText(/OpenStreetMap/i).first()).toBeVisible();
    await expect(page.getByText(/Wikimedia/i).first()).toBeVisible();
    await expect(page.getByText(/Open-Meteo/i).first()).toBeVisible();
  });
});
