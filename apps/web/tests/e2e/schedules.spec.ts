import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { mockPlanner } from "./support/planMocks.js";
import {
  detailId,
  groupSchedule,
  mockSchedule,
  mockSchedules,
  overBudgetDetail,
  scheduleSummary,
} from "./support/scheduleMocks.js";
import { mockStopReports } from "./support/stopReportMocks.js";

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
    // The keyboard user keeps their place in the filter row.
    await expect(group).toBeFocused();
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

test.describe("Saved schedule page", () => {
  test("focuses the heading and names the schedule in the title after opening a card", async ({
    page,
  }) => {
    await mockPlanner(page);
    await mockSchedules(page, [scheduleSummary(1)]);
    await mockSchedule(page);
    await mockStopReports(page);
    await page.goto("/plans?tab=saved");
    await page.getByRole("link", { name: /^Xem lịch trình/ }).click();
    const heading = page.getByRole("heading", {
      level: 1,
      name: /12 thg 12, 2026/,
    });
    await expect(heading).toBeFocused();
    await expect(page).toHaveTitle(
      "Lịch trình 12 thg 12, 2026 – 13 thg 12, 2026 · TripMind",
    );
    await expect(page).toHaveURL(new RegExp(`/schedules/${detailId}$`));
  });

  test("puts the timeline beside the cards from 1024 px and stacks them below", async ({
    page,
  }) => {
    await mockPlanner(page);
    const placeRequests = await mockSchedule(page);
    await mockStopReports(page);
    await page.goto(`/schedules/${detailId}`);
    const timeline = page.getByRole("heading", {
      name: "Lịch trình",
      exact: true,
      level: 2,
    });
    // The status card leads the cards beside the timeline.
    const spending = page.getByRole("heading", { name: "Trong giới hạn" });
    await expect(spending).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Chi phí dự kiến" }),
    ).toBeVisible();
    for (const width of [320, 390, 767, 768, 1023, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      const a = await timeline.boundingBox();
      const b = await spending.boundingBox();
      const sideBySide = b!.x > a!.x && Math.abs(b!.y - a!.y) < 40;
      expect(sideBySide, `side by side at ${width}px`).toBe(width >= 1024);
    }
    expect(placeRequests).toEqual([]);
  });

  test("reflows at 320 CSS px with text at 200%", async ({ page }) => {
    await mockPlanner(page);
    await mockSchedule(page);
    await mockStopReports(page);
    await page.setViewportSize({ width: 320, height: 800 });
    await page.goto(`/schedules/${detailId}`);
    await expect(page.getByRole("heading", { level: 1 })).toContainText(
      "12 thg 12",
    );
    // A wide font stands in for the Linux fonts in CI, so a local run on
    // another platform catches the same overflow.
    await page.addStyleTag({
      content:
        "html { font-size: 200%; } *, input { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }",
    });
    await expectNoOverflow(page);
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations in ${locale} ${theme}`, async ({ page }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSchedule(page);
      await mockStopReports(page);
      await page.goto(`/schedules/${detailId}`);
      await expect(
        page.getByRole("heading", { level: 2 }).first(),
      ).toBeVisible();
      await expectNoSeriousViolations(page);
    });
  }
});

test.describe("Saved schedule status", () => {
  for (const [locale, theme, over, cap] of [
    ["vi", "light", "Vượt ngân sách", "vượt mức chi tiêu cá nhân áp dụng"],
    ["en", "dark", "Over budget", "over the applicable personal cap"],
  ] as const) {
    test(`reads as text and has no axe violations when over budget in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSchedule(page, overBudgetDetail());
      await mockStopReports(page);
      await page.goto(`/schedules/${detailId}`);
      const card = page
        .getByRole("heading", { name: over, level: 2 })
        .locator("xpath=ancestor::section[1]");
      await expect(card).toBeVisible();
      // The status is words, so it stays readable without any color.
      await expect(card).toContainText(cap);
      await expect(page.getByText(cap).nth(1)).toBeVisible();
      await expectNoSeriousViolations(page);
    });
  }
});
