import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import {
  expectNoOverflow,
  setPreferences,
  type Locale,
  type Theme,
} from "../../support/browserChecks.js";
import {
  addStopThroughPicker,
  PLACES,
  saveScheduleFromPlanner,
  startPlanThroughForm,
  stopCard,
} from "../support/plannerPage.js";
import { tripDate } from "../support/planning.js";
import {
  openSavedScheduleDetail,
  openSharedEditorFromDetail,
  setSharedStopDuration,
  sharedStopCard,
  triggerSharedCheckAndReview,
} from "../support/sharedSchedulePage.js";
import {
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
} from "../support/travelGroups.js";

const WIDTHS = [320, 390, 768, 1024, 1440] as const;

test.describe("Shared itinerary editing accessibility, localization, and layout (FEAT-014-T05.5)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["vi", "dark"],
    ["en", "light"],
    ["en", "dark"],
  ] as [Locale, Theme][]) {
    test(`T05.5-AC-01: axe WCAG 2.2 AA passes in ${locale} ${theme}`, async () => {
      const linh = await seedAccount(`linh-a11y-${locale}-${theme}`);
      const groupName = `A11y ${locale} ${theme}`;
      const group = await prepareGroup(groupName, linh, []);
      await groupsApi(
        group.tokens.get(linh.accountId)!,
        "PATCH",
        `/groups/${group.groupId}`,
        { groupBudgetVnd: 3_000_000 },
      );

      const { page } = await sessions.open(linh);

      const day = tripDate(2);
      const sessionId = await startPlanThroughForm(page, {
        scope: "group",
        groupName,
        startingPlace: PLACES.postOffice,
        date: day,
      });
      await addStopThroughPicker(page, sessionId, PLACES.postOffice);
      const scheduleId = await saveScheduleFromPlanner(page);

      await setPreferences(page, locale, theme);
      await openSavedScheduleDetail(page, scheduleId);
      const detailScan = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      expect(detailScan.violations).toEqual([]);

      await openSharedEditorFromDetail(page, scheduleId);
      const editorScan = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      expect(editorScan.violations).toEqual([]);

      await setSharedStopDuration(
        sharedStopCard(
          page,
          /Bưu điện Trung tâm Sài Gòn|Saigon Central Post Office/i,
        ),
        60,
      );
      await triggerSharedCheckAndReview(page);
      const dialog = page.getByRole("dialog");
      await expect(dialog).toBeVisible();
      const reviewScan = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
        .analyze();
      expect(reviewScan.violations).toEqual([]);
      await page.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
    });
  }

  test("T05.5-AC-02: no horizontal overflow at supported widths", async () => {
    const linh = await seedAccount("linh-reflow");
    const group = await prepareGroup("Reflow Group", linh, []);
    await groupsApi(
      group.tokens.get(linh.accountId)!,
      "PATCH",
      `/groups/${group.groupId}`,
      { groupBudgetVnd: 3_000_000 },
    );

    const { page } = await sessions.open(linh);
    const day = tripDate(2);
    const sessionId = await startPlanThroughForm(page, {
      scope: "group",
      groupName: "Reflow Group",
      startingPlace: PLACES.postOffice,
      date: day,
    });
    await addStopThroughPicker(page, sessionId, PLACES.postOffice);
    const scheduleId = await saveScheduleFromPlanner(page);
    await openSharedEditorFromDetail(page, scheduleId);

    for (const width of WIDTHS) {
      await page.setViewportSize({ width, height: 800 });
      await expectNoOverflow(page);
    }
  });
});
