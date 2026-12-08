import { expect, test } from "@playwright/test";
import { mockPlanner } from "./support/planMocks.js";

test.describe("Plans routes", () => {
  test("keeps the skip link first on load and focuses headings after navigation", async ({
    page,
  }) => {
    await mockPlanner(page);
    await page.goto("/plans/new");
    await expect(
      page.getByRole("heading", { name: "Lập kế hoạch mới", level: 1 }),
    ).toBeVisible();
    await page.keyboard.press("Tab");
    await expect(
      page.getByRole("link", { name: "Đến nội dung chính" }),
    ).toBeFocused();

    await page
      .getByRole("navigation", { name: "Điều hướng chính" })
      .getByRole("link", { name: "Kế hoạch" })
      .click();
    await expect(
      page.getByRole("heading", { name: "Kế hoạch của tôi", level: 1 }),
    ).toBeFocused();
    await expect(page).toHaveTitle("Kế hoạch của tôi · TripMind");

    await page.getByRole("link", { name: "Lập kế hoạch mới" }).click();
    await expect(
      page.getByRole("heading", { name: "Lập kế hoạch mới", level: 1 }),
    ).toBeFocused();
    await expect(page).toHaveTitle("Lập kế hoạch mới · TripMind");
  });
});
