import { expect, test } from "@playwright/test";
import { post } from "../support/publishingFixtures.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
} from "./support/browserChecks.ts";
import { mockFeed, mockSignedOut } from "./support/publishingMocks.ts";

const promotionWithGallery = {
  ...post({
    postId: "7a8b9c0d-1e2f-4a3b-8c4d-5e6f7a8b9c0d",
    author: "Saigon Bites",
  }),
  kind: "promotion" as const,
  images: [
    {
      imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b01",
      url: "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='400' height='300'%3E%3Crect width='400' height='300' fill='%232563eb'/%3E%3C/svg%3E",
    },
    {
      imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b02",
      url: "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='400' height='300'%3E%3Crect width='400' height='300' fill='%2316a34a'/%3E%3C/svg%3E",
    },
    {
      imageId: "2c8f4a10-9e3b-4d7c-8a12-5f6e7d8c9b03",
      url: "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='400' height='300'%3E%3Crect width='400' height='300' fill='%23ea580c'/%3E%3C/svg%3E",
    },
  ],
};

test.describe("Promotions in shared feed", () => {
  test.beforeEach(async ({ page }) => {
    await mockSignedOut(page);
  });

  test("renders promotion badge, gallery, lightbox keyboard navigation, and passes axe/overflow checks", async ({
    page,
  }) => {
    await mockFeed(page, [promotionWithGallery, post()]);
    await page.goto("/moments");

    await expect(page.getByText("Quảng bá")).toBeVisible();
    const firstPhoto = page.getByRole("button", {
      name: "Ảnh 1 / 3 của Saigon Bites",
    });
    await expect(firstPhoto).toBeVisible();

    await expectNoSeriousViolations(page);
    await expectNoOverflow(page);

    await firstPhoto.click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByText("1 / 3")).toBeVisible();

    await page.keyboard.press("ArrowRight");
    await expect(dialog.getByText("2 / 3")).toBeVisible();

    await page.keyboard.press("Escape");
    await expect(dialog).not.toBeVisible();
    await expect(firstPhoto).toBeFocused();
  });
});
