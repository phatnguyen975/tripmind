import { expect, test } from "@playwright/test";
import {
  activateHcmR2,
  deactivateReleases,
  restoreHcmR1,
} from "../support/journeyHarness.js";

test.describe("Place Discovery — Release Change, Unavailability and Not Found (FEAT-002-T07.4)", () => {
  test.afterEach(async () => {
    await restoreHcmR1();
  });

  test("T07.4-AC1: handles stale continuation when release changes to hcm-r2", async ({
    page,
  }) => {
    await restoreHcmR1();
    await page.goto("/places?lang=en");
    await expect(page.getByText("hcm-r1")).toBeVisible();

    await activateHcmR2();
    await page.getByRole("button", { name: /Show more|Xem thêm/i }).click();

    const startAgain = page.getByRole("button", {
      name: /Start again|Bắt đầu lại|Tải lại/i,
    });
    await expect(startAgain).toBeVisible();
    await startAgain.click();

    await expect(page.getByText("hcm-r2")).toBeVisible();
  });

  test("T07.4-AC2: reports unavailability when no release is active and recovers", async ({
    page,
  }) => {
    await deactivateReleases();
    await page.goto("/places?lang=en");

    const tryAgain = page
      .getByRole("region", { name: /Results|Kết quả/i })
      .getByRole("button", {
        name: /Try again|Thử lại/i,
      });
    await expect(tryAgain).toBeVisible();

    await restoreHcmR1();
    await tryAgain.click();
    await expect(page.getByText("hcm-r1")).toBeVisible();
  });

  test("T07.4-AC3: renders Not Found screen for unknown place p999", async ({
    page,
  }) => {
    await restoreHcmR1();
    await page.goto("/places/p999?lang=en");

    const backLink = page.getByRole("link", {
      name: /Discover|Khám phá|Back/i,
    });
    await expect(backLink).toBeVisible();
  });
});
