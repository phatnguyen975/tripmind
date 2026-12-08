import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { mockPlanner } from "./support/planMocks.js";
import {
  groupSchedule,
  mockSchedules,
  scheduleSummary,
} from "./support/scheduleMocks.js";

const schedules = [
  scheduleSummary(1),
  groupSchedule(2, "overBudget", {
    group: {
      groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
      name: "Saigon Weekend",
    },
  }),
  groupSchedule(3, "withinLimits"),
  scheduleSummary(4, { creatorDisplayName: "Nguyễn Thị Minh Khai Hoàng" }),
];

/** Moves focus forward with Tab until the target has it. */
async function tabTo(page: Page, target: Locator) {
  for (let step = 0; step < 40; step++) {
    if (await target.evaluate((node) => node === document.activeElement)) {
      return;
    }
    await page.keyboard.press("Tab");
  }
  await expect(target).toBeFocused();
}

test.describe("Saved tab", () => {
  test("filters by group with the keyboard and marks the current link", async ({
    page,
  }) => {
    await mockPlanner(page);
    await mockSchedules(page, schedules);
    await page.goto("/plans?tab=saved");
    const filters = page.getByRole("navigation", { name: "Lọc theo nhóm" });
    const list = page.getByRole("list", { name: "Đã lưu" });
    await expect(list.getByRole("listitem")).toHaveCount(4);
    await expect(filters.getByRole("link", { name: "Tất cả" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    const group = filters.getByRole("link", { name: "Saigon Weekend" });
    await tabTo(page, group);
    await page.keyboard.press("Enter");
    await expect(group).toHaveAttribute("aria-current", "page");
    await expect(
      filters.getByRole("link", { name: "Tất cả" }),
    ).not.toHaveAttribute("aria-current");
    await expect(list.getByRole("listitem")).toHaveCount(2);
  });

  test("reflows without horizontal overflow in one or two columns", async ({
    page,
  }) => {
    await mockPlanner(page);
    await mockSchedules(page, schedules);
    await page.goto("/plans?tab=saved");
    const list = page.getByRole("list", { name: "Đã lưu" });
    await expect(list.getByRole("listitem")).toHaveCount(4);
    for (const width of [320, 390, 767, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      const [first, second] = await list.getByRole("listitem").all();
      const a = await first!.boundingBox();
      const b = await second!.boundingBox();
      // One column below 768 CSS px, two from 768 px.
      expect(a!.y === b!.y, `two columns at ${width}px`).toBe(width >= 768);
    }
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations in ${locale} ${theme}`, async ({ page }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSchedules(page, schedules);
      await page.goto("/plans?tab=saved");
      await expect(page.getByRole("listitem")).toHaveCount(4);
      await expectNoSeriousViolations(page);
    });
  }
});
