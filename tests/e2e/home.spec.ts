import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("home screen shows TripMind centered and without automated accessibility violations", async ({
  page,
}) => {
  await page.goto("/");

  await expect(page).toHaveTitle("TripMind");
  const heading = page.getByRole("heading", { name: "TripMind", level: 1 });
  await expect(heading).toBeVisible();

  const box = await heading.boundingBox();
  const viewport = page.viewportSize();
  expect(box).not.toBeNull();
  expect(viewport).not.toBeNull();
  expect(
    Math.abs(box!.x + box!.width / 2 - viewport!.width / 2),
  ).toBeLessThanOrEqual(1);
  expect(
    Math.abs(box!.y + box!.height / 2 - viewport!.height / 2),
  ).toBeLessThanOrEqual(1);

  const accessibility = await new AxeBuilder({ page }).analyze();
  expect(accessibility.violations).toEqual([]);
});
