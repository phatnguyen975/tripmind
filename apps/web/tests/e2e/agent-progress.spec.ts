import { expect, test, type Page } from "@playwright/test";
import {
  proposalRun,
  proposalSession,
  travelers,
} from "../support/proposalFixtures.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import {
  mockPlanner,
  mockSession,
  plannerSessionId,
} from "./support/planMocks.js";

const routePath = `/plans/${plannerSessionId}/agent`;
const widths = [320, 390, 767, 768, 1023, 1024, 1440];

const snapshot = (overrides: Record<string, unknown>) =>
  proposalRun({
    state: "processing",
    milestone: "findingCandidates",
    proposalAvailable: false,
    selectionRevision: null,
    actions: {
      editSelection: false,
      confirmSelection: false,
      adoptResult: false,
    },
    ...overrides,
  });

/**
 * A run whose first stream sends one newer snapshot and ends. Later streams
 * are refused, so the route stays in recovery until the run is read again.
 */
async function openRun(page: Page) {
  await mockPlanner(page);
  await mockSession(page, proposalSession(travelers(3)));
  const saved = snapshot({
    progressRevision: 2,
    milestone: "buildingSchedule",
  });
  const run = { current: snapshot({ progressRevision: 1 }) };
  await page.route(/\/agent-runs\/[0-9a-f-]{36}$/, (route) =>
    route.fulfill({ json: run.current }),
  );
  let streams = 0;
  await page.route(/\/agent-runs\/[0-9a-f-]{36}\/events$/, (route) => {
    streams += 1;
    if (streams === 1) {
      run.current = saved;
      return route.fulfill({
        contentType: "text/event-stream",
        body: `id: 2\nevent: progress\ndata: ${JSON.stringify(saved)}\n\n`,
      });
    }
    return route.fulfill({
      status: 503,
      contentType: "application/problem+json",
      json: {
        type: "urn:tripmind:problem:agent-stream-unavailable",
        title: "Progress stream unavailable",
        status: 503,
        detail: "Read the run instead.",
      },
    });
  });
  await page.goto(routePath);
  return run;
}

const copy = {
  vi: {
    bar: "Tiến độ lượt chạy",
    building: "Đang tạo lịch trình",
    paused:
      "Cập nhật trực tiếp đang tạm dừng. Đang hiển thị trạng thái đã lưu gần nhất.",
    check: "Kiểm tra lại",
    completed: "Đã hoàn tất",
    title: "Lượt lập lịch với AI",
  },
  en: {
    bar: "Run progress",
    building: "Building your itinerary",
    paused: "Live updates are paused. This is the last saved state.",
    check: "Check again",
    completed: "Completed",
    title: "Assistant run",
  },
} as const;

test.describe("Agent progress", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`recovers from a stream that ends after one event in ${locale} ${theme}`, async ({
      page,
    }) => {
      const names = copy[locale];
      await setPreferences(page, locale, theme);
      const run = await openRun(page);

      const bar = page.getByRole("progressbar", { name: names.bar });
      const paused = page.getByText(names.paused);
      const check = page.getByRole("button", { name: names.check });
      await expect(paused).toBeVisible();
      await expect(page.getByText(names.building).first()).toBeVisible();
      await expect(bar).toBeVisible();
      await expectNoSeriousViolations(page);
      for (const width of widths) {
        await page.setViewportSize({ width, height: 900 });
        await expect(check).toBeVisible();
        await expectNoOverflow(page);
      }

      run.current = snapshot({
        progressRevision: 3,
        state: "completed",
        milestone: "finished",
      });
      await check.focus();
      await page.keyboard.press("Enter");
      await expect(
        page.getByText(names.completed, { exact: true }),
      ).toBeVisible();
      await expect(paused).toHaveCount(0);
      await expect(bar).toHaveCount(0);
      await expect(
        page.getByRole("heading", { level: 1, name: names.title }),
      ).toBeFocused();
      await expect(page.getByTestId("progress-announcer")).toContainText(
        names.completed,
      );
      await expectNoSeriousViolations(page);
      await expectNoOverflow(page);
    });
  }

  for (const [preference, moves] of [
    ["no-preference", true],
    ["reduce", false],
  ] as const) {
    test(`${moves ? "animates" : "does not animate"} the indicator with motion preference ${preference}`, async ({
      page,
    }) => {
      await page.emulateMedia({ reducedMotion: preference });
      await openRun(page);
      const stripe = page
        .getByRole("progressbar", { name: copy.vi.bar })
        .locator("span");
      await expect(stripe).toBeVisible();
      await expect(stripe).toHaveCSS(
        "animation-name",
        moves ? "tm-progress" : "none",
      );
    });
  }
});
