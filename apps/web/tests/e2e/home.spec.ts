import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

for (const width of [320, 1280]) {
  test(`centers the home heading at ${width}px`, async ({ page }) => {
    await page.setViewportSize({ width, height: 720 });
    await page.goto("/");
    await expect(page).toHaveTitle("TripMind");
    const heading = page.getByRole("heading", { level: 1, name: "TripMind" });
    await expect(heading).toBeVisible();
    const box = await heading.boundingBox();
    if (!box) throw new Error("Heading has no layout box");
    expect(Math.abs(box.x + box.width / 2 - width / 2)).toBeLessThanOrEqual(1);
    expect(Math.abs(box.y + box.height / 2 - 360)).toBeLessThanOrEqual(1);
  });
}

test("serves the declared favicon as SVG", async ({ page, request }) => {
  await page.goto("/");
  const favicon = page.locator('link[rel="icon"]');
  await expect(favicon).toHaveAttribute("href", "/favicon.svg");
  const response = await request.get("/favicon.svg");
  expect(response.ok()).toBeTruthy();
  expect(response.headers()["content-type"]).toContain("image/svg+xml");
});

test("detects no accessibility violations on the home page", async ({
  page,
}) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "TripMind" })).toBeVisible();
  const results = await new AxeBuilder({ page }).analyze();
  expect(results.violations).toEqual([]);
});
