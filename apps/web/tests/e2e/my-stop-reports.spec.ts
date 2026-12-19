import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  groupAgentReport,
  individualManualReport,
} from "../support/stopFeedbackFixtures.js";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { mockPlanner } from "./support/planMocks.js";
import {
  detailId,
  mockSchedule,
  mockSchedules,
} from "./support/scheduleMocks.js";
import {
  mockMyStopReports,
  mockStopReports,
} from "./support/stopReportMocks.js";

const reports = [
  { ...individualManualReport, scheduleId: detailId },
  {
    ...groupAgentReport,
    reportId: "8e1c4a90-2d3f-4b7a-9c5e-000000000002",
    scheduleId: detailId,
    isCurrentRevision: false,
    reason: "too_far",
    group: {
      ...groupAgentReport.group,
      name: "Câu lạc bộ khám phá Sài Gòn cuối tuần",
    },
  },
];

const copy = {
  vi: {
    title: "Báo cáo điểm dừng của tôi",
    reason: /^Lý do/,
    unused: "Không phù hợp",
    link: "Quay lại lịch trình",
    more: "Xem thêm",
    clear: "Xóa bộ lọc",
    retry: "Thử lại",
  },
  en: {
    title: "My stop reports",
    reason: /^Reason/,
    unused: "Poor fit",
    link: "Back to schedule",
    more: "Show more",
    clear: "Clear filters",
    retry: "Try again",
  },
};

const widths = [320, 390, 768, 1024, 1440];

/** My Stop Reports with the first of two reports shown. */
async function openReports(page: Page, locale: "vi" | "en" = "vi") {
  await mockPlanner(page);
  const server = await mockMyStopReports(page, reports, 1);
  await page.goto("/stop-reports");
  const text = copy[locale];
  const items = page.getByRole("main").getByRole("listitem");
  await expect(items).toHaveCount(1);
  return {
    server,
    items,
    heading: page.getByRole("heading", { level: 1, name: text.title }),
    reason: page.getByRole("combobox", { name: text.reason }),
    link: items.first().getByRole("link", { name: text.link }),
    more: page.getByRole("button", { name: text.more }),
    clear: page.getByRole("button", { name: text.clear }),
    retry: page.getByRole("button", { name: text.retry }),
  };
}

async function choose(page: Page, reason: Locator, option: string) {
  await reason.click();
  await page.getByRole("option", { name: option }).click();
}

async function expectTarget(control: Locator) {
  const box = await control.boundingBox();
  expect(box!.height).toBeGreaterThanOrEqual(44);
  expect(box!.width).toBeGreaterThanOrEqual(44);
}

/** Moves focus forward with Tab until the control has it, then looks for it. */
async function expectVisibleFocus(page: Page, control: Locator) {
  for (let step = 0; step < 60; step++) {
    if (await control.evaluate((node) => node === document.activeElement)) {
      break;
    }
    await page.keyboard.press("Tab");
  }
  await expect(control).toBeFocused();
  const outline = await control.evaluate((node) => {
    const style = getComputedStyle(node);
    return [style.outlineStyle, Number.parseFloat(style.outlineWidth)];
  });
  expect(outline[0]).not.toBe("none");
  expect(outline[1]).toBeGreaterThan(0);
}

test.describe("My Stop Reports", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations in ${locale} ${theme}`, async ({ page }) => {
      await setPreferences(page, locale, theme);
      const screen = await openReports(page, locale);
      await screen.more.click();
      await expect(screen.items).toHaveCount(2);
      await expectNoViolations(page);

      await choose(page, screen.reason, copy[locale].unused);
      await expect(screen.clear).toBeVisible();
      await expectNoViolations(page);

      screen.server.failing = true;
      await screen.clear.click();
      await expect(screen.retry).toBeVisible();
      await expectNoViolations(page);
    });
  }

  test("reflows with 44 px controls at every width", async ({ page }) => {
    const screen = await openReports(page);
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      for (const control of [screen.reason, screen.link, screen.more]) {
        await expectTarget(control);
      }
    }
    await choose(page, screen.reason, copy.vi.unused);
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectTarget(screen.clear);
    }
    screen.server.failing = true;
    await screen.clear.click();
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectTarget(screen.retry);
    }
  });

  test("shows keyboard focus on every control", async ({ page }) => {
    const screen = await openReports(page);
    await expectVisibleFocus(page, screen.reason);
    await expectVisibleFocus(page, screen.link);
    await expectVisibleFocus(page, screen.more);

    await choose(page, screen.reason, copy.vi.unused);
    await expectVisibleFocus(page, screen.clear);
    screen.server.failing = true;
    await page.keyboard.press("Enter");
    await expect(screen.retry).toBeVisible();
    await expectVisibleFocus(page, screen.retry);
  });

  test("keeps every control at 320 CSS px with text at 200%", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 320, height: 800 });
    const screen = await openReports(page);
    // A wide font stands in for the Linux fonts in CI.
    await page.addStyleTag({
      content:
        "html { font-size: 200%; } *, input { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }",
    });
    await screen.more.click();
    await expect(screen.items).toHaveCount(2);
    await expectNoOverflow(page);
    for (const shown of [
      screen.heading,
      screen.reason,
      screen.link,
      page.getByText("Câu lạc bộ khám phá Sài Gòn cuối tuần"),
      page.getByText("Phiên bản cũ (v2)"),
    ]) {
      await expect(shown).toBeVisible();
    }

    await choose(page, screen.reason, copy.vi.unused);
    await expect(screen.clear).toBeVisible();
    await expectNoOverflow(page);
    screen.server.failing = true;
    await screen.clear.click();
    await expect(screen.retry).toBeVisible();
    await expectNoOverflow(page);
  });

  test("is reached from the plans page and a saved schedule", async ({
    page,
  }) => {
    await mockPlanner(page);
    await mockSchedules(page, []);
    await mockSchedule(page);
    await mockStopReports(page);
    await mockMyStopReports(page, reports);
    for (const path of ["/plans?tab=saved", `/schedules/${detailId}`]) {
      await page.goto(path);
      const link = page.getByRole("link", { name: copy.vi.title });
      for (const width of widths) {
        await page.setViewportSize({ width, height: 900 });
        await expectNoOverflow(page);
        await expectTarget(link);
      }
      await expectNoViolations(page);
      await expectVisibleFocus(page, link);
      await page.keyboard.press("Enter");
      await expect(
        page.getByRole("heading", { level: 1, name: copy.vi.title }),
      ).toBeFocused();
    }
  });
});
