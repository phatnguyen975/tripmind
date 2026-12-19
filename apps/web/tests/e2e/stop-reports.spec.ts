import { expect, test, type Locator, type Page } from "@playwright/test";
import { individualManualReport } from "../support/stopFeedbackFixtures.js";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { mockPlanner } from "./support/planMocks.js";
import {
  detailId,
  mockSchedule,
  scheduleDetail,
} from "./support/scheduleMocks.js";
import { mockStopReports } from "./support/stopReportMocks.js";

const own = { ...individualManualReport, revision: 2 };
const reports = [
  own,
  {
    ...own,
    reportId: "8e1c4a90-2d3f-4b7a-9c5e-000000000002",
    revision: 1,
    isCurrentRevision: false,
    reason: "too_far",
    reporter: { ...own.reporter, displayName: "Nguyễn Thị Minh Khai Hoàng" },
    isOwnReport: false,
  },
];

const copy = {
  vi: {
    heading: "Báo cáo trên lịch trình này",
    chip: "Đã báo cáo: Đã đóng cửa",
    reason: /^Lý do/,
    stop: /^Điểm dừng/,
    unused: "Không phù hợp",
    more: "Xem thêm",
    clear: "Xóa bộ lọc",
  },
  en: {
    heading: "Reports on this schedule",
    chip: "Reported: Closed",
    reason: /^Reason/,
    stop: /^Stop/,
    unused: "Poor fit",
    more: "Show more",
    clear: "Clear filters",
  },
};

/** The saved schedule with one chip and a first page of reports. */
async function openSchedule(page: Page, locale: "vi" | "en" = "vi") {
  await mockPlanner(page);
  await mockSchedule(page, { ...scheduleDetail(), revision: 2 });
  await mockStopReports(page, reports, 1);
  await page.goto(`/schedules/${detailId}`);
  // The page itself is a section too, so the reports are found by their name.
  const section = page.getByRole("region", { name: copy[locale].heading });
  await expect(page.getByText(copy[locale].chip)).toBeVisible();
  await expect(section.getByRole("listitem")).toHaveCount(1);
  return {
    section,
    reason: section.getByRole("combobox", { name: copy[locale].reason }),
    stop: section.getByRole("combobox", { name: copy[locale].stop }),
    more: section.getByRole("button", { name: copy[locale].more }),
    clear: section.getByRole("button", { name: copy[locale].clear }),
  };
}

/** Filters to a reason nothing was reported for. */
async function emptyByReason(page: Page, reason: Locator, option: string) {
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

test.describe("Reports on the saved schedule", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations in ${locale} ${theme}`, async ({ page }) => {
      await setPreferences(page, locale, theme);
      const controls = await openSchedule(page, locale);
      await controls.more.click();
      await expect(controls.section.getByRole("listitem")).toHaveCount(2);
      await expectNoViolations(page);

      await emptyByReason(page, controls.reason, copy[locale].unused);
      await expect(controls.clear).toBeVisible();
      await expectNoViolations(page);
    });
  }

  test("reflows with 44 px controls at every width", async ({ page }) => {
    const controls = await openSchedule(page);
    for (const width of [320, 390, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      for (const control of [controls.reason, controls.stop, controls.more]) {
        await expectTarget(control);
      }
    }
    await emptyByReason(page, controls.reason, copy.vi.unused);
    for (const width of [320, 390, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectTarget(controls.clear);
    }
  });

  test("shows keyboard focus on every control", async ({ page }) => {
    const controls = await openSchedule(page);
    await expectVisibleFocus(page, controls.reason);
    await expectVisibleFocus(page, controls.stop);
    await expectVisibleFocus(page, controls.more);

    // An empty result, reached and left with the keyboard alone.
    await emptyByReason(page, controls.reason, copy.vi.unused);
    await expectVisibleFocus(page, controls.clear);
    await page.keyboard.press("Enter");
    await expect(controls.more).toBeVisible();
  });

  test("keeps every control and chip at 320 CSS px with text at 200%", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 320, height: 800 });
    const controls = await openSchedule(page);
    // A wide font stands in for the Linux fonts in CI.
    await page.addStyleTag({
      content:
        "html { font-size: 200%; } *, input { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }",
    });
    await expectNoOverflow(page);
    for (const shown of [
      controls.reason,
      controls.stop,
      controls.more,
      page.getByText(copy.vi.chip),
      controls.section.getByText("Phiên bản hiện tại (v2)"),
    ]) {
      await expect(shown).toBeVisible();
    }
    await emptyByReason(page, controls.reason, copy.vi.unused);
    await expect(controls.clear).toBeVisible();
    await expectNoOverflow(page);
  });
});
