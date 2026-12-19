import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  adminAgentReport,
  adminManualReport,
} from "../support/stopFeedbackFixtures.js";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { mockSignedIn } from "./support/publishingMocks.js";
import { mockAdminStopReports } from "./support/stopReportMocks.js";

const path = "/admin/stop-reports";
const widths = [320, 390, 768, 1024, 1440];
const groupName = "Câu lạc bộ khám phá Sài Gòn cuối tuần";
const reports = [
  {
    ...adminAgentReport,
    group: { ...adminAgentReport.group, name: groupName },
  },
  { ...adminManualReport, isCurrentRevision: false, reason: "closed" },
];

const copy = {
  vi: {
    title: "Quản trị báo cáo điểm dừng",
    nav: "Báo cáo điểm dừng",
    reason: /^Lý do/,
    mode: /^Chế độ/,
    schedule: "Mã lịch trình (scheduleId)",
    run: "Mã chạy (runId)",
    apply: "Áp dụng bộ lọc",
    more: "Xem thêm",
    clear: "Xóa bộ lọc",
    retry: "Thử lại",
    unused: "Sai giá",
    denied: "Không có quyền truy cập (403)",
  },
  en: {
    title: "Stop report administration",
    nav: "Stop reports",
    reason: /^Reason/,
    mode: /^Mode/,
    schedule: "Schedule ID",
    run: "Run ID",
    apply: "Apply filters",
    more: "Show more",
    clear: "Clear filters",
    retry: "Try again",
    unused: "Wrong price",
    denied: "Access denied (403)",
  },
};

/** The queue with the first of two reports shown. */
async function openQueue(page: Page, locale: "vi" | "en" = "vi") {
  await mockSignedIn(page, "admin");
  const server = await mockAdminStopReports(page, reports, 1);
  await page.goto(path);
  const text = copy[locale];
  const items = page.getByRole("main").getByRole("listitem");
  await expect(items).toHaveCount(1);
  return {
    server,
    items,
    heading: page.getByRole("heading", { level: 1, name: text.title }),
    nav: page.getByRole("link", { name: text.nav, exact: true }),
    reason: page.getByRole("combobox", { name: text.reason }),
    mode: page.getByRole("combobox", { name: text.mode }),
    schedule: page.getByRole("textbox", { name: text.schedule }),
    run: page.getByRole("textbox", { name: text.run }),
    apply: page.getByRole("button", { name: text.apply }),
    link: items.first().getByRole("link"),
    more: page.getByRole("button", { name: text.more }),
    clear: page.getByRole("button", { name: text.clear }),
    retry: page.getByRole("button", { name: text.retry }),
    alert: page.getByRole("main").getByRole("alert"),
  };
}

async function choose(page: Page, filter: Locator, option: string) {
  await filter.click();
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

test.describe("Admin Stop Reports", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations in ${locale} ${theme}`, async ({ page }) => {
      await setPreferences(page, locale, theme);
      const screen = await openQueue(page, locale);
      await screen.more.click();
      await expect(screen.items).toHaveCount(2);
      await expectNoViolations(page);

      await screen.run.fill("RUN-42");
      await screen.apply.click();
      await expect(screen.alert).toContainText("invalid-stop-report-query");
      await expectNoViolations(page);

      await mockSignedIn(page, "member");
      await page.goto(path);
      await expect(
        page.getByRole("heading", { level: 1, name: copy[locale].denied }),
      ).toBeVisible();
      await expectNoViolations(page);
    });
  }

  test("reflows with 44 px controls at every width", async ({ page }) => {
    const screen = await openQueue(page);
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      for (const control of [
        screen.nav,
        screen.reason,
        screen.mode,
        screen.schedule,
        screen.run,
        screen.apply,
        screen.link,
        screen.more,
      ]) {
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

  test("lines up the filters that share a row", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    const screen = await openQueue(page);
    const tops = [];
    for (const control of [screen.reason, screen.mode, screen.schedule]) {
      tops.push((await control.boundingBox())!.y);
    }
    expect(new Set(tops).size, tops.join(", ")).toBe(1);
  });

  test("shows keyboard focus on every control", async ({ page }) => {
    const screen = await openQueue(page);
    for (const control of [
      screen.nav,
      screen.reason,
      screen.mode,
      screen.schedule,
      screen.run,
      screen.apply,
      screen.link,
      screen.more,
    ]) {
      await expectVisibleFocus(page, control);
    }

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
    const screen = await openQueue(page);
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
      screen.nav,
      screen.reason,
      screen.mode,
      screen.schedule,
      screen.run,
      screen.apply,
      screen.link,
      page.getByText(groupName),
      page.getByText("Agent Run"),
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
});
