import { expect, test, type Locator, type Page } from "@playwright/test";
import { agentAllowance, mockAllowance } from "../support/agentAllowance.ts";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
  type Locale,
} from "./support/browserChecks.js";
import {
  mockPlanner,
  mockSession,
  plannerSession,
  plannerSessionId,
} from "./support/planMocks.js";

const plannerPath = `/plans/${plannerSessionId}`;
const widths = [320, 390, 767, 768, 1024, 1440];

const itinerary = {
  "2026-12-12": [
    {
      stopId: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
      placeId: "p001",
      startMinute: 540,
      endMinute: 630,
    },
  ],
};

const text = {
  vi: {
    panel: "Trợ lý lập lịch",
    group: "Lượt Agent Mode hôm nay",
    refresh: "Làm mới số lượt",
    refreshed: "Đã cập nhật số lượt.",
    start: "Tìm địa điểm",
    manual: "tạo kế hoạch thủ công",
    save: "Lưu lịch trình",
  },
  en: {
    panel: "Itinerary assistant",
    group: "Agent Mode runs today",
    refresh: "Refresh runs left",
    refreshed: "Runs left updated.",
    start: "Find places",
    manual: "create a manual plan",
    save: "Save schedule",
  },
} as const;

const states = {
  "runs left": {
    scope: "individual",
    body: agentAllowance(),
    chip: { vi: "Còn lượt", en: "Runs left" },
    sentence: {
      vi: "Còn 2 trong 5 lượt cá nhân hôm nay. Đặt lại lúc 00:00 ngày 21/12/2026.",
      en: "2 of 5 individual runs left today. Resets at 00:00 on 21 Dec 2026.",
    },
  },
  "used up": {
    scope: "group",
    body: agentAllowance({
      scope: "group",
      status: "exhausted",
      dailyLimit: 10,
      used: 10,
      remaining: 0,
    }),
    chip: { vi: "Hết lượt hôm nay", en: "Used up today" },
    sentence: {
      vi: "Còn 0 trong 10 lượt dùng chung của nhóm Saigon Weekend hôm nay. Đặt lại lúc 00:00 ngày 21/12/2026.",
      en: "0 of 10 shared runs left today for Saigon Weekend. Resets at 00:00 on 21 Dec 2026.",
    },
  },
  paused: {
    scope: "individual",
    body: agentAllowance({
      status: "disabled",
      dailyLimit: 0,
      used: 0,
      remaining: 0,
    }),
    chip: { vi: "Đang tạm khoá", en: "Paused" },
    sentence: {
      vi: "Còn 0 trong 0 lượt cá nhân hôm nay.",
      en: "0 of 0 individual runs left today.",
    },
  },
} as const;

async function open(
  page: Page,
  {
    locale = "en" as Locale,
    scope = "individual" as "individual" | "group",
    answer = agentAllowance(),
  } = {},
) {
  await mockPlanner(page);
  await mockSession(page, plannerSession({ mode: "agent", scope, itinerary }));
  const allowance = await mockAllowance(page, answer);
  await page.goto(plannerPath);
  const panel = page.getByRole("region", { name: text[locale].panel });
  const group = panel.getByRole("group", { name: text[locale].group });
  await expect(group.getByRole("paragraph")).toBeVisible();
  return {
    allowance,
    panel,
    group,
    refresh: panel.getByRole("button", { name: text[locale].refresh }),
    start: panel.getByRole("button", { name: text[locale].start }),
    manual: panel.getByRole("link", { name: text[locale].manual }),
  };
}

async function expectLargeTarget(control: Locator) {
  const box = (await control.boundingBox())!;
  expect(box.width).toBeGreaterThanOrEqual(44);
  expect(box.height).toBeGreaterThanOrEqual(44);
}

/** Tabs from the refresh button over each following control of the panel. */
async function expectVisibleFocus(page: Page, controls: Locator[]) {
  for (const [index, control] of controls.entries()) {
    if (index === 0) {
      // Reached by keyboard, so the focus ring applies.
      await control.focus();
      await page.keyboard.press("Shift+Tab");
    }
    await page.keyboard.press("Tab");
    await expect(control).toBeFocused();
    await expect(control).not.toHaveCSS("outline-style", "none");
  }
}

test.describe("Agent allowance", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    for (const [name, state] of Object.entries(states)) {
      test(`shows ${name} at every width in ${locale} ${theme}`, async ({
        page,
      }) => {
        await setPreferences(page, locale, theme);
        const { group, refresh, start, manual } = await open(page, {
          locale,
          scope: state.scope,
          answer: state.body,
        });
        await expect(
          group.getByText(state.chip[locale], { exact: true }),
        ).toBeVisible();
        await expect(group.getByRole("paragraph")).toHaveText(
          state.sentence[locale],
        );
        const held = name !== "runs left";
        if (held) {
          await expect(start).toHaveAttribute("aria-disabled", "true");
          await expect(start).toHaveAccessibleDescription(
            new RegExp(text[locale].manual),
          );
          await expect(manual).toHaveAttribute("href", "/plans/new");
        } else {
          await expect(start).not.toHaveAttribute("aria-disabled", "true");
          await expect(manual).toHaveCount(0);
        }
        await expectNoViolations(page);

        // The editor and Save stay below the panel.
        await expect(
          page.getByTestId("planner-itinerary").getByRole("listitem"),
        ).toHaveCount(1);
        await expect(
          page.getByRole("button", { name: text[locale].save }),
        ).toBeVisible();

        for (const width of widths) {
          await page.setViewportSize({ width, height: 900 });
          await expectNoOverflow(page);
          await expectLargeTarget(refresh);
          if (held) await expectLargeTarget(manual);
        }
        await expectVisibleFocus(
          page,
          held ? [refresh, manual, start] : [refresh, start],
        );
      });
    }
  }

  for (const [name, state] of Object.entries(states)) {
    test(`loses nothing with text at 200% when ${name}`, async ({ page }) => {
      await page.setViewportSize({ width: 320, height: 900 });
      await setPreferences(page, "vi", "light");
      const { panel, group, refresh, start, manual } = await open(page, {
        locale: "vi",
        scope: state.scope,
        answer: state.body,
      });
      await page.addStyleTag({ content: "html { font-size: 200%; }" });
      await expectNoOverflow(page);
      for (const part of [
        group.getByText(state.chip.vi, { exact: true }),
        group.getByRole("paragraph"),
        refresh,
        start,
        ...(name === "runs left" ? [] : [manual]),
      ]) {
        await part.scrollIntoViewIfNeeded();
        await expect(part).toBeInViewport();
        const box = (await part.boundingBox())!;
        expect(box.x).toBeGreaterThanOrEqual(0);
        expect(box.x + box.width).toBeLessThanOrEqual(320);
      }
      // The date may reach into the panel padding, never past the panel.
      expect(
        await panel.evaluate((node) => node.scrollWidth - node.clientWidth),
      ).toBeLessThanOrEqual(0);
      await page.screenshot({
        path: test.info().outputPath("large-text.png"),
        fullPage: true,
      });
      await expectLargeTarget(refresh);
    });
  }

  test("names the refresh button in a tooltip on hover and focus", async ({
    page,
  }) => {
    // A scroll closes a tooltip, and a late one from moving focus would.
    await page.setViewportSize({ width: 1280, height: 2000 });
    await setPreferences(page, "en", "light");
    const { refresh, start } = await open(page);
    const tooltip = page.getByRole("tooltip");
    await refresh.hover();
    await expect(tooltip).toHaveText(text.en.refresh);
    await page.keyboard.press("Escape");
    await expect(tooltip).toHaveCount(0);

    await page.mouse.move(0, 0);
    await start.focus();
    await page.keyboard.press("Shift+Tab");
    await expect(refresh).toBeFocused();
    await expect(tooltip).toHaveText(text.en.refresh);
  });

  test("reads again from the keyboard and enables Start on a new day", async ({
    page,
  }) => {
    await setPreferences(page, "en", "light");
    const { allowance, group, refresh, start } = await open(page, {
      answer: states.paused.body,
    });
    await expect(start).toHaveAttribute("aria-disabled", "true");
    allowance.current = agentAllowance({ used: 0, remaining: 5 });
    await refresh.focus();
    await page.keyboard.press("Enter");

    await expect(group.getByText("Runs left", { exact: true })).toBeVisible();
    await expect(refresh).toBeFocused();
    await expect(page.getByTestId("agent-announcer")).toHaveText(
      text.en.refreshed,
    );
    await expect(start).not.toHaveAttribute("aria-disabled", "true");
  });

  const refusals = {
    "used up": {
      problem: "agent-daily-allowance-exhausted",
      after: states["used up"],
      alert: {
        vi: "Không thể bắt đầu: nhóm đã dùng hết lượt dùng chung hôm nay. Bản nháp của bạn không thay đổi. Có thể bắt đầu lượt mới sau 00:00 ngày 21/12/2026.",
        en: "Couldn't start: the group's shared runs are used up today. Your draft is unchanged. A new run can start after 00:00 on 21 Dec 2026.",
      },
    },
    paused: {
      problem: "agent-daily-allowance-disabled",
      after: states.paused,
      alert: {
        vi: "Không thể bắt đầu: lượt Agent Mode cá nhân mới đang bị tạm khoá. Bản nháp của bạn không thay đổi.",
        en: "Couldn't start: new individual runs are paused. Your draft is unchanged.",
      },
    },
  } as const;

  /** Presses Start by keyboard on a display that still shows runs left. */
  async function startRefused(
    page: Page,
    locale: Locale,
    refusal: (typeof refusals)[keyof typeof refusals],
  ) {
    const { scope, body } = refusal.after;
    const opened = await open(page, {
      locale,
      scope,
      answer: agentAllowance({ scope }),
    });
    await page.route(/\/agent-runs$/, (route) =>
      route.fulfill({
        status: 429,
        contentType: "application/problem+json",
        json: {
          type: `urn:tripmind:problem:${refusal.problem}`,
          title: "Refused",
          status: 429,
          detail: "Refused.",
          scope,
          dailyLimit: body.dailyLimit,
          accountingDate: body.accountingDate,
          resetAt: body.resetAt,
        },
      }),
    );
    opened.allowance.current = body;
    await opened.start.focus();
    await page.keyboard.press("Enter");
    const alert = opened.panel.getByRole("alert");
    await expect(alert).toHaveText(refusal.alert[locale]);
    return { ...opened, alert };
  }

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    for (const [name, refusal] of Object.entries(refusals)) {
      test(`focuses the alert of a ${name} refusal in ${locale} ${theme}`, async ({
        page,
      }) => {
        await setPreferences(page, locale, theme);
        const { group, start, alert } = await startRefused(
          page,
          locale,
          refusal,
        );
        // Focus is on the alert itself, with a visible ring.
        await expect(alert).toBeFocused();
        await expect(alert).not.toHaveCSS("outline-style", "none");
        await expect(
          group.getByText(refusal.after.chip[locale], { exact: true }),
        ).toBeVisible();
        await expect(start).toHaveAttribute("aria-disabled", "true");
        await expectNoViolations(page);

        for (const width of widths) {
          await page.setViewportSize({ width, height: 900 });
          await expectNoOverflow(page);
          await expect(alert).toBeVisible();
        }
      });
    }
  }

  test("reflows the refusal alert with text at 200%", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 900 });
    await setPreferences(page, "vi", "light");
    const { panel, alert } = await startRefused(
      page,
      "vi",
      refusals["used up"],
    );
    await page.addStyleTag({ content: "html { font-size: 200%; }" });
    await expectNoOverflow(page);
    await alert.scrollIntoViewIfNeeded();
    const box = (await alert.boundingBox())!;
    expect(box.x).toBeGreaterThanOrEqual(0);
    expect(box.x + box.width).toBeLessThanOrEqual(320);
    expect(
      await panel.evaluate((node) => node.scrollWidth - node.clientWidth),
    ).toBeLessThanOrEqual(0);
    await page.screenshot({
      path: test.info().outputPath("refusal-large-text.png"),
      fullPage: true,
    });
  });
});
