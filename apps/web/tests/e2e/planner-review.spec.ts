import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { mockPlanner, plannerSessionId } from "./support/planMocks.js";
import {
  estimateChanged,
  mockSave,
  mockSessions,
  problemsSession,
  saveableSession,
  scheduleInvalid,
  stopOpening,
} from "./support/reviewMocks.js";
import {
  detailId,
  mockSchedule,
  scheduleDetail,
} from "./support/scheduleMocks.js";
import { mockStopReports } from "./support/stopReportMocks.js";

const plannerPath = `/plans/${plannerSessionId}`;
const created = { status: 201, json: scheduleDetail() };

const names = {
  vi: {
    panel: "Chi phí và kiểm tra",
    save: "Lưu lịch trình",
    dialog: "Xem lại và lưu lịch trình",
    changed: "Chi phí dự kiến đã thay đổi",
    again: "Kiểm tra lại",
    goTo: /Đến điểm dừng/,
    view: "Xem chi phí",
    bar: "Tóm tắt chi phí",
  },
  en: {
    panel: "Spending and checks",
    save: "Save schedule",
    dialog: "Review and save the schedule",
    changed: "The estimated spending changed",
    again: "Check again",
    goTo: /Go to stop/,
    view: "View spending",
    bar: "Spending summary",
  },
};

/** Moves focus forward with Tab until the target has it. */
async function tabTo(page: Page, target: Locator) {
  for (let step = 0; step < 200; step++) {
    if (await target.evaluate((node) => node === document.activeElement)) {
      return;
    }
    await page.keyboard.press("Tab");
  }
  await expect(target).toBeFocused();
}

const panelOf = (page: Page, locale: "vi" | "en" = "en") =>
  page.getByRole("region", { name: names[locale].panel });

async function open(page: Page, session: object, locale: "vi" | "en" = "en") {
  await setPreferences(page, locale, "light");
  await mockPlanner(page);
  const sessions = await mockSessions(page, session);
  await page.goto(plannerPath);
  await expect(panelOf(page, locale)).toBeVisible();
  return sessions;
}

test.describe("Planner review: keyboard paths", () => {
  test("Go to stop focuses the stop card and Check again keeps focus", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    const sessions = await open(page, problemsSession());
    const region = panelOf(page);
    const goTo = region.getByRole("button", { name: names.en.goTo }).first();
    await tabTo(page, goTo);
    await page.keyboard.press("Enter");
    await expect(
      page.locator(`li[data-stop-id="${stopOpening}"]`),
    ).toBeFocused();

    const again = region.getByRole("button", { name: names.en.again });
    await tabTo(page, again);
    const before = sessions.reads();
    await page.keyboard.press("Enter");
    // Exactly one more read of the session.
    await expect.poll(sessions.reads).toBe(before + 1);
    await expect(again).toBeFocused();
  });

  test("Save opens the dialog with focus inside it and Escape returns focus", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await open(page, saveableSession());
    const save = panelOf(page).getByRole("button", { name: names.en.save });
    await tabTo(page, save);
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: names.en.dialog });
    await expect(dialog).toBeVisible();
    await expect(dialog.locator(":focus")).toHaveCount(1);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(save).toBeFocused();
  });

  test("the changed-estimate confirmation receives focus", async ({ page }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await open(page, saveableSession());
    await mockSave(page, estimateChanged);
    const save = panelOf(page).getByRole("button", { name: names.en.save });
    await tabTo(page, save);
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: names.en.dialog });
    await tabTo(page, dialog.getByRole("button", { name: names.en.save }));
    await page.keyboard.press("Enter");
    const changed = page.getByRole("dialog", { name: names.en.changed });
    await expect(changed).toBeVisible();
    await expect(changed.getByRole("heading", { level: 2 })).toBeFocused();
  });

  test("a Save rejected for problems focuses the panel heading", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await open(page, saveableSession());
    await mockSave(page, scheduleInvalid);
    const save = panelOf(page).getByRole("button", { name: names.en.save });
    await tabTo(page, save);
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: names.en.dialog });
    await tabTo(page, dialog.getByRole("button", { name: names.en.save }));
    await page.keyboard.press("Enter");
    await expect(dialog).toBeHidden();
    await expect(
      panelOf(page).getByRole("heading", { name: names.en.panel }),
    ).toBeFocused();
    await expect(save).toBeDisabled();
  });

  test("a successful Save lands on the schedule with the confirmation and focus on its heading", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 900 });
    await open(page, saveableSession());
    await mockSave(page, created);
    await mockSchedule(page);
    await mockStopReports(page);
    const save = panelOf(page).getByRole("button", { name: names.en.save });
    await tabTo(page, save);
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: names.en.dialog });
    await tabTo(page, dialog.getByRole("button", { name: names.en.save }));
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(new RegExp(`/schedules/${detailId}$`));
    await expect(
      page.getByRole("status").filter({ hasText: "Schedule saved" }),
    ).toBeVisible();
    await expect(page.getByRole("heading", { level: 1 })).toBeFocused();
  });

  test("at 390 CSS px View spending focuses the panel heading", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await open(page, saveableSession());
    const view = page
      .getByRole("region", { name: names.en.bar })
      .getByRole("button", { name: names.en.view });
    await tabTo(page, view);
    await page.keyboard.press("Enter");
    await expect(
      panelOf(page).getByRole("heading", { name: names.en.panel }),
    ).toBeFocused();
  });
});

test.describe("Planner review: layout", () => {
  test("shows the bar below 1024 CSS px, hides it from 1024 px, and never overflows", async ({
    page,
  }) => {
    await open(page, problemsSession());
    const bar = page.getByRole("region", { name: names.en.bar });
    for (const width of [320, 390, 767, 768, 1023, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      if (width < 1024) await expect(bar, `bar at ${width}`).toBeVisible();
      else await expect(bar, `bar at ${width}`).toBeHidden();
    }
  });

  test("does not overflow at 320 CSS px with text enlarged to 200%", async ({
    page,
  }) => {
    await open(page, problemsSession());
    await page.setViewportSize({ width: 320, height: 900 });
    await page.addStyleTag({ content: "html { font-size: 200% }" });
    await expectNoOverflow(page);
    await expect(
      page.getByRole("region", { name: names.en.bar }),
    ).toBeVisible();
  });

  for (const width of [320, 390]) {
    test(`never hides a focused control under the bar at ${width} CSS px`, async ({
      page,
    }) => {
      await open(page, problemsSession());
      await page.setViewportSize({ width, height: 700 });
      const bar = page.getByRole("region", { name: names.en.bar });
      await expect(bar).toBeVisible();
      let checked = 0;
      for (let step = 0; step < 160; step++) {
        await page.keyboard.press("Tab");
        const covered = await page.evaluate(() => {
          const active = document.activeElement;
          const barNode = document.querySelector("[data-summary-bar]");
          if (!active || !barNode || barNode.contains(active)) return null;
          if (active === document.body) return null;
          const a = active.getBoundingClientRect();
          const b = barNode.getBoundingClientRect();
          // The page scrolled the focused control into view; it must not
          // overlap the bar.
          const inView = a.bottom > 0 && a.top < window.innerHeight;
          return inView && a.bottom > b.top + 1 && a.top < b.bottom - 1;
        });
        if (covered === null) continue;
        checked += 1;
        expect(covered, `control ${step} under the bar`).toBe(false);
      }
      expect(checked).toBeGreaterThan(20);
    });
  }

  test("renders with reduced motion", async ({ page }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.setViewportSize({ width: 390, height: 800 });
    await open(page, problemsSession());
    await expect(
      page.getByRole("region", { name: names.en.bar }),
    ).toBeVisible();
    await expect(panelOf(page)).toBeVisible();
  });
});

test.describe("Planner review: accessibility", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations on the planner with problems, warnings and a flagged participant in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSessions(page, problemsSession());
      await page.goto(plannerPath);
      await expect(panelOf(page, locale)).toBeVisible();
      for (const width of [1280, 390]) {
        await page.setViewportSize({ width, height: 900 });
        await expectNoViolations(page);
      }
      // The group case: no page text names a cap amount.
      const text = await page.locator("body").innerText();
      expect(text).not.toMatch(/800[.,]?000/);
    });

    test(`has no axe violations on the Save review dialog in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSessions(page, saveableSession());
      await page.goto(plannerPath);
      await panelOf(page, locale)
        .getByRole("button", { name: names[locale].save })
        .click();
      await expect(
        page.getByRole("dialog", { name: names[locale].dialog }),
      ).toBeVisible();
      await expectNoViolations(page);
    });

    test(`has no axe violations on the changed-estimate dialog in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSessions(page, saveableSession());
      await mockSave(page, estimateChanged);
      await page.goto(plannerPath);
      await panelOf(page, locale)
        .getByRole("button", { name: names[locale].save })
        .click();
      await page
        .getByRole("dialog", { name: names[locale].dialog })
        .getByRole("button", { name: names[locale].save })
        .click();
      await expect(
        page.getByRole("dialog", { name: names[locale].changed }),
      ).toBeVisible();
      await expectNoViolations(page);
    });
  }
});
