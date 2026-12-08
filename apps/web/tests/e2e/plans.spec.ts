import { expect, test } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { draft, mockPlanner, saigonWeekend } from "./support/planMocks.js";

const drafts = [
  draft(2, {
    scope: "group",
    group: { groupId: saigonWeekend, name: "Saigon Weekend" },
    startDate: "2026-12-19",
    endDate: "2026-12-19",
  }),
  draft(1, { updatedAt: "2026-12-06T03:00:00Z" }),
];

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

    await page.getByRole("link", { name: "Lập kế hoạch mới" }).first().click();
    await expect(
      page.getByRole("heading", { name: "Lập kế hoạch mới", level: 1 }),
    ).toBeFocused();
    await expect(page).toHaveTitle("Lập kế hoạch mới · TripMind");
  });
});

test.describe("In progress tab", () => {
  test("marks the current tab and reflows without horizontal overflow", async ({
    page,
  }) => {
    await mockPlanner(page, { drafts });
    await page.goto("/plans");
    const tabs = page.getByRole("navigation", { name: "Kế hoạch" });
    await expect(tabs.getByRole("link", { name: "Đang lập" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    await expect(
      tabs.getByRole("link", { name: "Đã lưu" }),
    ).not.toHaveAttribute("aria-current");
    const list = page.getByRole("list", { name: "Đang lập" });
    await expect(list.getByRole("listitem")).toHaveCount(2);
    for (const width of [320, 390, 767, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      const [first, second] = await list.getByRole("listitem").all();
      const a = await first!.boundingBox();
      const b = await second!.boundingBox();
      // One column below 768 CSS px, two from 768 px.
      expect(a!.y === b!.y, `two columns at ${width}px`).toBe(width >= 768);
    }
    await tabs.getByRole("link", { name: "Đã lưu" }).click();
    await expect(tabs.getByRole("link", { name: "Đã lưu" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations in ${locale} ${theme}, including the cancel dialog`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page, { drafts });
      await page.goto("/plans");
      await expect(page.getByRole("listitem")).toHaveCount(2);
      await expectNoSeriousViolations(page);
      await page
        .getByRole("button", {
          name: locale === "vi" ? /^Huỷ bản nháp/ : /^Cancel draft/,
        })
        .first()
        .click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await expectNoSeriousViolations(page);
    });
  }
});
