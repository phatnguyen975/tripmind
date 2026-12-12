import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import {
  draft,
  mockPlanner,
  mockSession,
  mockStart,
  saigonWeekend,
} from "./support/planMocks.js";
import {
  groupDetails,
  groupId,
  mockGroupDetails,
  mockTripParticipants,
} from "./support/groupMocks.js";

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

// 2026-12-07 10:00 in Ho Chi Minh City.
const clock = new Date("2026-12-07T03:00:00Z");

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
    const saved = tabs.getByRole("link", { name: "Đã lưu" });
    await saved.focus();
    await page.keyboard.press("Enter");
    await expect(saved).toHaveAttribute("aria-current", "page");
    // Switching tabs keeps focus on the chosen tab.
    await expect(saved).toBeFocused();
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

test.describe("New plan form", () => {
  test("completes and submits an individual trip with the keyboard only", async ({
    page,
  }) => {
    await page.clock.setFixedTime(clock);
    await mockPlanner(page);
    await mockSession(page);
    const bodies = await mockStart(page);
    await page.goto("/plans/new");
    await expect(
      page.getByRole("radio", { name: "Một mình tôi" }),
    ).toBeChecked();

    await tabTo(page, page.getByLabel(/Ngày bắt đầu/));
    // Chromium's date field takes month, day and year in the en-US order.
    await page.keyboard.type("12122026");
    await tabTo(page, page.getByLabel(/Số ngày/));
    await page.keyboard.press("ControlOrMeta+A");
    await page.keyboard.type("2");
    const place = page.getByRole("combobox", { name: /Điểm xuất phát/ });
    await tabTo(page, place);
    await page.keyboard.type("ben");
    await expect(
      page.getByRole("option", { name: "Chợ Bến Thành" }),
    ).toBeVisible();
    await page.keyboard.press("ArrowDown");
    await page.keyboard.press("Enter");
    await expect(place).toHaveValue("Chợ Bến Thành");
    await tabTo(page, page.getByLabel(/Ngân sách của bạn/));
    await page.keyboard.type("1000000");
    await tabTo(page, page.getByRole("button", { name: "Bắt đầu lập lịch" }));
    await page.keyboard.press("Enter");

    await expect(
      page.getByRole("heading", { name: "Lập lịch trình", level: 1 }),
    ).toBeFocused();
    expect(bodies).toEqual([
      {
        scope: "individual",
        days: [
          { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
          { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
        ],
        startingPlaceId: "p017",
        individualBudgetVnd: 1000000,
      },
    ]);
  });

  test("reflows at 320 CSS px with text at 200%", async ({ page }) => {
    await page.clock.setFixedTime(clock);
    await mockPlanner(page);
    await page.setViewportSize({ width: 320, height: 800 });
    await page.goto("/plans/new");
    await page.getByRole("button", { name: "Bắt đầu lập lịch" }).click();
    await expect(page.getByRole("alert")).toBeVisible();
    await expectNoOverflow(page);
    // A wide font stands in for the Linux fonts in CI, so a local run on
    // another platform catches the same overflow.
    await page.addStyleTag({
      content:
        "html { font-size: 200%; } *, input { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }",
    });
    await page
      .getByRole("checkbox", { name: "Cùng khung giờ mọi ngày" })
      .click();
    await expectNoOverflow(page);
  });

  test("operates the scope and group radio groups with the keyboard", async ({
    page,
  }) => {
    await page.clock.setFixedTime(clock);
    await mockPlanner(page);
    await page.goto("/plans/new");
    const individual = page.getByRole("radio", { name: "Một mình tôi" });
    await tabTo(page, individual);
    await page.keyboard.press("ArrowRight");
    await expect(page.getByRole("radio", { name: "Một nhóm" })).toBeChecked();
    await page.keyboard.press("Tab");
    const groups = page.getByRole("radiogroup", { name: "Nhóm" });
    await expect(groups.getByRole("radio").first()).toBeFocused();
    await page.keyboard.press("Space");
    await expect(
      groups.getByRole("radio", { name: /Saigon Weekend/ }),
    ).toBeChecked();
    await page.keyboard.press("ArrowDown");
    await expect(
      groups.getByRole("radio", { name: /Chưa có ngân sách/ }),
    ).toBeChecked();
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations with errors shown in ${locale} ${theme}`, async ({
      page,
    }) => {
      await page.clock.setFixedTime(clock);
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await page.goto("/plans/new");
      await page
        .getByRole("button", {
          name: locale === "vi" ? "Bắt đầu lập lịch" : "Start planning",
        })
        .click();
      await expect(page.getByRole("alert")).toBeVisible();
      await expectNoSeriousViolations(page);
      await page
        .getByRole("checkbox", {
          name:
            locale === "vi"
              ? "Cùng khung giờ mọi ngày"
              : "Same hours every day",
        })
        .click();
      await page
        .getByRole("radio", { name: locale === "vi" ? "Một nhóm" : "A group" })
        .click();
      await expect(page.getByRole("radiogroup")).toBeVisible();
      await expectNoSeriousViolations(page);
    });
  }
});

test.describe("New plan planning mode", () => {
  test("moves between the modes with the keyboard", async ({ page }) => {
    await mockPlanner(page);
    await page.goto("/plans/new");
    const manual = page.getByRole("radio", { name: "Tự lập lịch" });
    await expect(manual).toBeChecked();
    await tabTo(page, manual);
    await page.keyboard.press("ArrowRight");
    const agent = page.getByRole("radio", { name: "Lập lịch với AI" });
    await expect(agent).toBeChecked();
    await expect(agent).toBeFocused();
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`fits every width without axe violations in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await page.goto("/plans/new");
      const agent = page.getByRole("radio", {
        name: locale === "vi" ? "Lập lịch với AI" : "Plan with AI",
      });
      await agent.check();
      await expectNoSeriousViolations(page);
      for (const width of [320, 390, 767, 768, 1024, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        await expect(agent).toBeVisible();
        await expectNoOverflow(page);
      }
    });
  }
});

test.describe("Group page entry points", () => {
  test("Plan a group trip opens New plan with the group preselected", async ({
    page,
  }) => {
    await page.clock.setFixedTime(clock);
    await mockPlanner(page);
    await mockGroupDetails(page, () =>
      groupDetails({
        groupBudgetVnd: 3000000,
        myCapVnd: null,
        effectiveCapVnd: null,
      }),
    );
    await mockTripParticipants(page);
    await page.goto(`/groups/${groupId}`);
    const card = page.getByRole("region", { name: "Chuyến đi nhóm" });
    await expect(
      card.getByRole("link", { name: "Lịch trình của nhóm" }),
    ).toHaveAttribute("href", `/plans?tab=saved&group=${groupId}`);
    await card.getByRole("link", { name: "Lập kế hoạch nhóm" }).click();
    await expect(
      page.getByRole("heading", { name: "Lập kế hoạch mới", level: 1 }),
    ).toBeFocused();
    await expect(page.getByRole("radio", { name: "Một nhóm" })).toBeChecked();
    await expect(
      page.getByRole("radio", { name: /Saigon Weekend/ }),
    ).toBeChecked();
  });
});
