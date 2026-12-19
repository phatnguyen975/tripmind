import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  adminAgentReport,
  adminManualReport,
  agentReportDetail,
  manualReportDetail,
} from "../support/stopFeedbackFixtures.js";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { mockSignedIn } from "./support/publishingMocks.js";
import {
  mockAdminStopReport,
  mockAdminStopReports,
} from "./support/stopReportMocks.js";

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

const evidence = agentReportDetail.runEvidence;
const stopId = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
/** Every tool, and the widest values the evidence can hold. */
const details = [
  {
    ...agentReportDetail,
    group: { ...agentReportDetail.group, name: groupName },
    runEvidence: {
      ...evidence,
      status: "awaiting_confirmation",
      toolCalls: [
        ...evidence.toolCalls,
        {
          eventNo: 11,
          stageRevision: 3,
          tool: "get_travel_time",
          origin: null,
          argumentsValid: null,
          outcome: "interrupted",
          recordedAt: "2026-12-17T09:13:00Z",
          durationMs: null,
        },
      ],
      blockedViolations: [
        ...evidence.blockedViolations,
        { eventNo: null, code: "travelGap", date: null, placeId: null, stopId },
      ],
    },
  },
  manualReportDetail,
];
const detailPath = `${path}/${agentReportDetail.reportId}`;
const missingPath = `${path}/not-a-uuid`;

const detailCopy = {
  vi: {
    evidence: "Bằng chứng chạy Agent (Đã lọc dữ liệu nhạy cảm)",
    calls: "Lịch sử gọi công cụ (Tool Calls)",
    back: /Quay lại danh sách/,
    notice: /Lịch trình Manual Mode/,
    missing: "Không tìm thấy lịch trình hoặc báo cáo (404)",
    retry: "Thử lại",
  },
  en: {
    evidence: "Sanitized Agent Run Evidence",
    calls: "Tool Calls",
    back: /Back to list/,
    notice: /Manual Mode schedule/,
    missing: "Schedule or report not found (404)",
    retry: "Try again",
  },
};

async function openDetail(
  page: Page,
  locale: "vi" | "en" = "vi",
  at = detailPath,
) {
  await mockSignedIn(page, "admin");
  const server = await mockAdminStopReport(page, details);
  await page.goto(at);
  const text = detailCopy[locale];
  const main = page.getByRole("main");
  return {
    server,
    main,
    back: main.getByRole("link", { name: text.back }),
    evidence: main.getByRole("region", { name: text.evidence }),
    scroll: main.getByRole("region", { name: text.calls, exact: true }),
    table: main.getByRole("table", { name: text.calls }),
    cards: main.getByRole("list", { name: text.calls }),
    notice: main.getByText(text.notice),
    missing: main.getByRole("alert"),
    retry: main.getByRole("button", { name: text.retry }),
  };
}

test.describe("Admin Run Evidence Detail", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations in ${locale} ${theme}`, async ({ page }) => {
      await setPreferences(page, locale, theme);
      const screen = await openDetail(page, locale);
      await expect(screen.table).toBeVisible();
      await expectNoViolations(page);
      await page.setViewportSize({ width: 390, height: 900 });
      await expect(screen.cards).toBeVisible();
      await expectNoViolations(page);

      await page.goto(`${path}/${manualReportDetail.reportId}`);
      await expect(screen.notice).toBeVisible();
      await expectNoViolations(page);

      await page.goto(missingPath);
      await expect(screen.missing).toContainText(detailCopy[locale].missing);
      await expectNoViolations(page);
    });
  }

  test("reflows, stacking the tool calls below 640 CSS px", async ({
    page,
  }) => {
    const screen = await openDetail(page);
    await expect(screen.evidence).toBeVisible();
    for (const width of [...widths, 639, 640]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectTarget(screen.back);
      if (width >= 640) {
        await expect(screen.table).toBeVisible();
        await expect(screen.scroll).toHaveAttribute("tabindex", "0");
        await expect(screen.cards).toBeHidden();
      } else {
        await expect(screen.cards).toBeVisible();
        await expect(screen.table).toBeHidden();
      }
      await expect(screen.main).toContainText("get_travel_time");
    }
  });

  test("keeps the other states usable at every width", async ({ page }) => {
    const screen = await openDetail(page, "vi", missingPath);
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectTarget(screen.back);
    }
    await page.goto(`${path}/${manualReportDetail.reportId}`);
    await expect(screen.notice).toBeVisible();
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectTarget(screen.back);
    }
    screen.server.failing = true;
    await page.goto(detailPath);
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectTarget(screen.retry);
    }
  });

  test("shows keyboard focus on every control", async ({ page }) => {
    const screen = await openDetail(page);
    await expect(screen.table).toBeVisible();
    await expectVisibleFocus(page, screen.back);
    await expectVisibleFocus(page, screen.scroll);

    screen.server.failing = true;
    await page.reload();
    await expect(screen.retry).toBeVisible();
    await expectVisibleFocus(page, screen.retry);
  });

  test("keeps all content at 320 CSS px with text at 200%", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 320, height: 800 });
    const screen = await openDetail(page);
    await expect(screen.cards).toBeVisible();
    await page.addStyleTag({
      content:
        "html { font-size: 200%; } * { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }",
    });
    await expectNoOverflow(page);
    for (const text of [
      evidence.runId,
      stopId,
      "Chờ xác nhận",
      "get_travel_time",
      "travelGap",
      groupName,
    ]) {
      await expect(screen.main.getByText(text).first()).toBeVisible();
    }
    await expect(screen.back).toBeVisible();
    await expectNoOverflow(page);

    for (const [at, shown] of [
      [`${path}/${manualReportDetail.reportId}`, screen.notice],
      [missingPath, screen.missing],
    ] as const) {
      await page.goto(at);
      await page.addStyleTag({
        content:
          "html { font-size: 200%; } * { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }",
      });
      await expect(shown).toBeVisible();
      await expectNoOverflow(page);
    }
  });
});
