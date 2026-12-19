import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  expectNoDialogOverflow,
  expectNoOverflow,
  expectNoViolations,
  type Locale,
  type Theme,
} from "../../support/browserChecks.js";
import {
  confirmAgentRun,
  openAgentSession,
  proposalTurn,
  queueModelTurns,
  resetModel,
  startAgentRun,
  waitForRunState,
  type ModelTurn,
} from "../support/agentHarness.js";
import { PLACES, saveScheduleFromPlanner } from "../support/plannerPage.js";
import { individualStartBody, tripDate } from "../support/planning.js";
import {
  fileStopReport,
  listScheduleReports,
  openAdminStopReport,
  openAdminStopReports,
  openMyStopReports,
  openReportDialog,
  openScheduleReports,
  prepareTripGroup,
  replaceStop,
  saveStopSchedule,
  type ReportReason,
} from "../support/stopReports.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
  type SyntheticAccount,
} from "../support/travelGroups.js";

// 639 and 640 are the two sides of the Tool Calls breakpoint.
const WIDTHS = [320, 390, 639, 640, 768, 1024, 1440] as const;
const DESKTOP = 1280;
const CARDS_BELOW = 640;

const COPY = {
  vi: {
    place: "Bưu điện Trung tâm Sài Gòn",
    closed: /^Đã đóng cửa/,
    wrongPrice: /^Sai giá/,
    tooFar: /^Quá xa/,
    submit: "Gửi báo cáo",
    showMore: "Xem thêm",
    cancel: "Hủy",
    reload: "Tải lại phiên bản mới nhất",
    success: "Đã ghi nhận báo cáo điểm dừng.",
    duplicate:
      "Bạn đã gửi báo cáo với lý do này cho điểm dừng trên phiên bản hiện tại.",
    stale:
      "Lịch trình vừa được cập nhật lên phiên bản mới hơn. Hãy tải lại phiên bản mới nhất trước khi báo cáo.",
    mine: "Báo cáo điểm dừng của tôi",
    queue: "Quản trị báo cáo điểm dừng",
    evidence: "Bằng chứng chạy Agent (Đã lọc dữ liệu nhạy cảm)",
    calls: "Lịch sử gọi công cụ (Tool Calls)",
  },
  en: {
    place: "Saigon Central Post Office",
    closed: /^Closed/,
    wrongPrice: /^Wrong price/,
    tooFar: /^Too far away/,
    submit: "Submit report",
    showMore: "Show more",
    cancel: "Cancel",
    reload: "Reload latest schedule",
    success: "Stop report recorded.",
    duplicate:
      "You already submitted this reason for the selected stop on this revision.",
    stale:
      "This itinerary has a newer revision. Reload the latest revision before reporting this stop.",
    mine: "My stop reports",
    queue: "Stop report administration",
    evidence: "Sanitized Agent Run Evidence",
    calls: "Tool Calls",
  },
};

const main = (page: Page) => page.getByRole("main");
const cards = (scope: Locator) => scope.getByRole("listitem");
const heading = (page: Page, name: string) =>
  page.getByRole("heading", { level: 1, name });

/** Applies a language and a theme, which the next reload shows. */
async function show(page: Page, locale: Locale, theme: Theme): Promise<void> {
  await page.evaluate(
    ([nextLocale, nextTheme]) => {
      window.localStorage.setItem("tripmind-locale", nextLocale!);
      window.localStorage.setItem("tripmind-theme", nextTheme!);
    },
    [locale, theme],
  );
  // A navigation that cuts the session renewal off would sign the member out.
  const renewed = page.waitForResponse((res) =>
    res.url().endsWith("/accounts/session/renewal"),
  );
  await page.reload();
  await renewed;
}

/** Resizes the window. */
async function setWidth(page: Page, width: number): Promise<void> {
  await page.setViewportSize({ width, height: 800 });
}

/** The element that holds the focus shows it, inside the window. */
async function expectFocusShown(page: Page): Promise<void> {
  const focused = page.locator(":focus");
  await expect(focused).toBeInViewport();
  const outline = await focused.evaluate((node) => {
    const style = getComputedStyle(node);
    return {
      element: node.outerHTML.slice(0, 120),
      style: style.outlineStyle,
      width: Number.parseFloat(style.outlineWidth),
    };
  });
  expect(outline.style, outline.element).not.toBe("none");
  expect(outline.width, outline.element).toBeGreaterThan(0);
}

/**
 * Presses Tab until the control has the focus, checking that every position
 * on the way shows it.
 */
async function tabTo(page: Page, control: Locator): Promise<void> {
  for (let step = 0; step < 80; step++) {
    if (await control.evaluate((node) => node === document.activeElement)) {
      return;
    }
    await page.keyboard.press("Tab");
    // Past the last control the focus is on no element of the page.
    if (await page.evaluate(() => document.activeElement !== document.body)) {
      await expectFocusShown(page);
    }
  }
}

/** Every visible control of the scope is at least 44 CSS px each way. */
async function expectTargets(scope: Locator): Promise<void> {
  const targets = await scope
    .locator("a[href], button, input, select, textarea, [tabindex='0']")
    .evaluateAll((nodes) =>
      nodes.flatMap((node) => {
        // A radio button is pressed through its label.
        const target = node.matches("input[type=radio]")
          ? node.closest("label")!
          : node;
        if (target.closest("[aria-hidden='true']")) return [];
        const { width, height } = target.getBoundingClientRect();
        if (width === 0 || height === 0) return [];
        return [{ element: target.outerHTML.slice(0, 120), width, height }];
      }),
    );
  expect(targets.length).toBeGreaterThan(0);
  expect(targets.filter((t) => t.width < 43.9 || t.height < 43.9)).toEqual([]);
}

/**
 * No sideways scroll and large enough targets at every width, and at 320 CSS
 * px with the text doubled. The page must be loaded again afterwards to lose
 * the doubled text.
 */
async function expectReflow(
  page: Page,
  scope: Locator,
  atWidth?: (width: number) => Promise<void>,
): Promise<void> {
  const check = async () => {
    await expectNoOverflow(page);
    await expectNoDialogOverflow(page);
    await expectTargets(scope);
  };
  for (const width of WIDTHS) {
    await setWidth(page, width);
    await atWidth?.(width);
    await check();
  }
  await setWidth(page, 320);
  // A wide font stands in for the Linux fonts in CI.
  await page.addStyleTag({
    content:
      "html { font-size: 200%; } *, input { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }",
  });
  await check();
  await setWidth(page, DESKTOP);
}

/**
 * The queue's next page, read from the real API, is added below the first.
 * Earlier journeys leave reports behind, so the total is not fixed.
 */
async function expectOlderReports(page: Page, label: string): Promise<void> {
  const links = () =>
    cards(main(page))
      .getByRole("link")
      .evaluateAll((nodes) => nodes.map((node) => node.getAttribute("href")));
  const newest = await links();
  const answers: number[] = [];
  page.on("response", (res) => {
    if (
      res.request().method() === "GET" &&
      /\/admin\/stop-reports\?(.*&)?cursor=/.test(res.url())
    ) {
      answers.push(res.status());
    }
  });

  await page.getByRole("button", { name: label }).click();

  await expect
    .poll(async () => (await links()).length)
    .toBeGreaterThan(newest.length);
  const all = await links();
  expect(all.slice(0, newest.length)).toEqual(newest);
  expect(new Set(all).size).toBe(all.length);
  expect(answers).toEqual([200]);
}

/** A generated schedule of the post office, then the museum. */
function draft(date: string, start: string, end: string): ModelTurn {
  return {
    output: {
      stops: [
        { place: "p014", start: "09:00", end: "09:45" },
        { place: "p005", start, end },
      ].map((visit) => ({
        date,
        ...visit,
        items: [{ item: `${visit.place}-m1`, qty: 1, for: ["traveler-1"] }],
      })),
    },
  };
}

/**
 * The member's Agent Mode schedule, whose run repaired a visit to the museum
 * during its break, with one report on it.
 */
async function reportedAgentSchedule(
  sessions: MemberSessions,
  member: SyntheticAccount,
) {
  const token = await apiAccessToken(member);
  const date = tripDate(3);
  const sessionId = await openAgentSession(token, {
    ...individualStartBody(date),
    days: [{ date, opensAtMinute: 480, closesAtMinute: 1260 }],
  });
  const runId = await startAgentRun(token, sessionId, proposalTurn({ date }));
  await waitForRunState(sessionId, "awaiting_confirmation");
  await queueModelTurns(
    draft(date, "11:00", "12:00"),
    draft(date, "10:15", "11:15"),
  );
  expect((await confirmAgentRun(token, sessionId, runId)).status).toBe(202);
  await waitForRunState(sessionId, "completed");
  const { page } = await sessions.open(member);
  await page.goto(`/plans/${sessionId}`);
  const scheduleId = await saveScheduleFromPlanner(page);
  const reportId = await fileStopReport(token, scheduleId, "too_far");
  return { scheduleId, reportId };
}

/** A group schedule with one report of the fellow member. */
async function reportedGroupSchedule(
  linh: SyntheticAccount,
  minh: SyntheticAccount,
) {
  const { groupId, token } = await prepareTripGroup(linh, [minh]);
  const scheduleId = await saveStopSchedule(token(linh), [tripDate(2)], {
    groupId,
  });
  await fileStopReport(token(minh), scheduleId, "closed");
  const report = (reason: ReportReason) =>
    fileStopReport(token(linh), scheduleId, reason);
  /** Another member replaces the stop, so an open page is now stale. */
  const update = () =>
    replaceStop(token(minh), scheduleId, {
      placeId: PLACES.postOffice.id,
      startMinute: 600,
      endMinute: 660,
    });
  return { scheduleId, token: token(linh), report, update };
}

async function accounts() {
  return Promise.all([
    seedAccount("Linh"),
    seedAccount("Minh"),
    seedAccount("An Admin", "admin"),
  ]);
}

test.describe("Stop feedback accessibility, localization and layout (FEAT-011-T05.6)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await sessions.closeAll();
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`T05.6-AC-1: axe passes on the five surfaces in ${locale} ${theme}`, async () => {
      test.slow();
      const copy = COPY[locale];
      const [linh, minh, admin] = await accounts();
      const agent = await reportedAgentSchedule(sessions, linh);
      const group = await reportedGroupSchedule(linh, minh);
      const scan = async (page: Page) => {
        await expect(page.locator("html")).toHaveAttribute("lang", locale);
        await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
        await expectNoViolations(page);
      };

      const { page } = await sessions.open(linh);
      await show(page, locale, theme);
      const section = await openScheduleReports(page, group.scheduleId);
      await expect(cards(section)).toHaveCount(1);
      await scan(page);

      const dialog = await openReportDialog(page, copy.place);
      await scan(page);

      // Filed elsewhere while the dialog is open: a duplicate.
      await dialog.getByRole("radio", { name: copy.wrongPrice }).check();
      await group.report("wrong_price");
      await dialog.getByRole("button", { name: copy.submit }).click();
      await expect(dialog.getByRole("alert")).toContainText(copy.duplicate);
      await scan(page);
      await dialog.getByRole("button", { name: copy.cancel }).click();

      await group.update();
      await openReportDialog(page, copy.place);
      await dialog.getByRole("radio", { name: copy.tooFar }).check();
      await dialog.getByRole("button", { name: copy.submit }).click();
      await expect(dialog.getByRole("alert")).toContainText(copy.stale);
      await scan(page);

      await openMyStopReports(page);
      await expect(heading(page, copy.mine)).toBeVisible();
      await expect(cards(main(page))).toHaveCount(2);
      await scan(page);

      const operator = await sessions.open(admin);
      await show(operator.page, locale, theme);
      await openAdminStopReports(operator.page, {
        scheduleId: agent.scheduleId,
      });
      await expect(heading(operator.page, copy.queue)).toBeVisible();
      await expect(cards(main(operator.page))).toHaveCount(1);
      await scan(operator.page);

      await openAdminStopReport(operator.page, agent.reportId);
      const evidence = operator.page.getByRole("region", {
        name: copy.evidence,
      });
      await expect(evidence.locator("tbody tr").first()).toBeVisible();
      await scan(operator.page);
      // Narrow, the calls are cards instead of a table.
      await setWidth(operator.page, 390);
      await expect(
        evidence.getByRole("list", { name: copy.calls }),
      ).toBeVisible();
      await scan(operator.page);
    });
  }

  for (const locale of ["vi", "en"] as const) {
    test(`T05.6-AC-2: the five surfaces reflow with large targets in ${locale}`, async () => {
      test.slow();
      const copy = COPY[locale];
      const [linh, minh, admin] = await accounts();
      const agent = await reportedAgentSchedule(sessions, linh);
      const group = await reportedGroupSchedule(linh, minh);
      // More than a page of reports, so both lists offer "Show more".
      const token = await apiAccessToken(linh);
      for (let i = 0; i < 5; i++) {
        const scheduleId = await saveStopSchedule(token, [tripDate(2)]);
        for (const reason of [
          "closed",
          "wrong_price",
          "too_far",
          "poor_fit",
        ] as const) {
          await fileStopReport(token, scheduleId, reason);
        }
      }

      const { page } = await sessions.open(linh);
      await show(page, locale, "light");
      const section = await openScheduleReports(page, group.scheduleId);
      await expect(page.locator("html")).toHaveAttribute("lang", locale);
      await expect(cards(section)).toHaveCount(1);
      await expectReflow(page, section, () =>
        expectTargets(
          main(page).locator("[id^='stop-control-']").locator(".."),
        ),
      );

      await openScheduleReports(page, group.scheduleId);
      const dialog = await openReportDialog(page, copy.place);
      await dialog.getByRole("radio", { name: copy.wrongPrice }).check();
      await group.report("wrong_price");
      await dialog.getByRole("button", { name: copy.submit }).click();
      await expect(dialog.getByRole("alert")).toContainText(copy.duplicate);
      await expectReflow(page, dialog);

      await openMyStopReports(page);
      await expect(cards(main(page))).toHaveCount(20);
      await expectReflow(page, main(page));

      const operator = await sessions.open(admin);
      await show(operator.page, locale, "light");
      await openAdminStopReports(operator.page);
      await expect(cards(main(operator.page))).toHaveCount(20);
      await expectOlderReports(operator.page, copy.showMore);
      await expectReflow(operator.page, main(operator.page));

      await openAdminStopReport(operator.page, agent.reportId);
      const detail = main(operator.page);
      await expect(
        detail.getByRole("region", { name: copy.evidence }),
      ).toBeVisible();
      await expectReflow(operator.page, detail, async (width) => {
        const list = detail.getByRole("list", { name: copy.calls });
        const scroller = detail.getByRole("region", {
          name: copy.calls,
          exact: true,
        });
        if (width < CARDS_BELOW) {
          await expect(list).toBeVisible();
          await expect(scroller).toHaveCount(0);
          await expect(detail.getByRole("table")).toHaveCount(0);
        } else {
          await expect(scroller.getByRole("table")).toBeVisible();
          await expect(scroller).toHaveAttribute("tabindex", "0");
          await scroller.focus();
          await expect(scroller).toBeFocused();
          await expect(list).toHaveCount(0);
        }
      });
    });
  }

  test("T05.6-AC-3: a traveler reports with the keyboard alone, with shown focus and live messages", async () => {
    const copy = COPY.vi;
    const [linh, minh] = await accounts();
    const group = await reportedGroupSchedule(linh, minh);
    const { page } = await sessions.open(linh);
    await openScheduleReports(page, group.scheduleId);
    const trigger = page.getByRole("button", {
      name: `Báo cáo ${copy.place}`,
    });
    const dialog = page.getByRole("dialog");
    const radio = (name: RegExp) => dialog.getByRole("radio", { name });
    const submit = dialog.getByRole("button", { name: copy.submit });
    const announced = page.locator("[aria-live='polite']");
    const openByKeyboard = async () => {
      await page.keyboard.press("Enter");
      await expect(dialog.getByRole("heading")).toBeFocused();
      await expectFocusShown(page);
    };
    const chooseAndSubmit = async (reason: RegExp) => {
      await tabTo(page, radio(reason));
      await expect(radio(reason)).toBeFocused();
      await page.keyboard.press("Space");
      await expect(radio(reason)).toBeChecked();
      await tabTo(page, submit);
      await expect(submit).toBeFocused();
      await page.keyboard.press("Enter");
    };

    await tabTo(page, trigger);
    await expect(trigger).toBeFocused();
    await openByKeyboard();
    await chooseAndSubmit(copy.closed);
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();
    await expectFocusShown(page);
    await expect(announced.filter({ hasText: copy.success })).toBeVisible();
    // The member's own report and the fellow member's.
    expect(
      await listScheduleReports(group.token, group.scheduleId),
    ).toHaveLength(2);

    // A report filed elsewhere while the dialog is open.
    await openByKeyboard();
    await group.report("wrong_price");
    await chooseAndSubmit(copy.wrongPrice);
    await expect(dialog.getByRole("alert")).toContainText(copy.duplicate);
    // The focus stays on a shown position inside the dialog.
    await expect(dialog.locator(":focus")).toHaveCount(1);
    await expectFocusShown(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();
    await expectFocusShown(page);

    await openByKeyboard();
    await group.update();
    await chooseAndSubmit(copy.tooFar);
    await expect(dialog.getByRole("alert")).toContainText(copy.stale);
    const reload = dialog.getByRole("button", { name: copy.reload });
    await tabTo(page, reload);
    await expect(reload).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(dialog).toBeHidden();
    // The reported stop is gone, so the page heading takes the focus.
    await expect(page.getByRole("heading", { level: 1 })).toBeFocused();
    await expectFocusShown(page);
  });
});
