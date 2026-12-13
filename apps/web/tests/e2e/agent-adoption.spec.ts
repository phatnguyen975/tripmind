import { expect, test, type Page } from "@playwright/test";
import {
  agentResult,
  proposal,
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

const widths = [320, 390, 767, 768, 1023, 1024, 1440];

/** A limited run whose result has violations, and a newer draft elsewhere. */
async function openResult(page: Page) {
  const people = travelers(3);
  const session = proposalSession(people);
  await mockPlanner(page);
  await mockSession(page, session);
  await page.route(/\/agent-runs\/[0-9a-f-]{36}$/, (route) =>
    route.fulfill({
      json: proposalRun({
        progressRevision: 6,
        state: "limited",
        phase: "repair",
        resultAvailable: true,
        actions: {
          editSelection: false,
          confirmSelection: false,
          adoptResult: true,
        },
      }),
    }),
  );
  await page.route(/\/agent-runs\/[0-9a-f-]{36}\/proposal$/, (route) =>
    route.fulfill({ json: proposal(people) }),
  );
  await page.route(/\/agent-runs\/[0-9a-f-]{36}\/result$/, (route) =>
    route.fulfill({ json: agentResult(people, { state: "invalid" }) }),
  );
  await page.route(/\/result\/adoption$/, (route) => {
    session.draft = { draftRevision: 3, itinerary: [] };
    return route.fulfill({
      status: 409,
      contentType: "application/problem+json",
      json: {
        type: "urn:tripmind:problem:planning-revision-stale",
        title: "Workspace revision changed",
        status: 409,
        detail: "Review the current session before replacing the draft.",
        currentInputRevision: 1,
        currentDraft: session.draft,
      },
    });
  });
  await page.goto(`/plans/${plannerSessionId}/agent`);
}

const copy = {
  vi: {
    use: "Dùng kết quả này",
    title: "Thay bản nháp bằng kết quả này?",
    confirm: "Thay bằng kết quả này",
    changed: "Bản nháp đã thay đổi. Hãy xem lại trước khi dùng kết quả.",
    review: "Xem lại trong trang kế hoạch",
  },
  en: {
    use: "Use this result",
    title: "Replace the draft with this result?",
    confirm: "Replace with this result",
    changed: "Your draft changed. Review it before using the result.",
    review: "Review it in the planner",
  },
} as const;

async function expectFits(page: Page) {
  await expectNoSeriousViolations(page);
  for (const width of widths) {
    await page.setViewportSize({ width, height: 900 });
    await expectNoOverflow(page);
  }
}

test.describe("Agent result adoption", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`asks in a dialog that fits every width in ${locale} ${theme}`, async ({
      page,
    }) => {
      const names = copy[locale];
      await setPreferences(page, locale, theme);
      await page.setViewportSize({ width: 320, height: 700 });
      await openResult(page);

      const use = page.getByRole("button", { name: names.use });
      await use.focus();
      await page.keyboard.press("Enter");
      const dialog = page.getByRole("dialog", { name: names.title });
      await expect(dialog).toBeVisible();
      await expectFits(page);
      await expect(dialog).toBeInViewport();
      await page.keyboard.press("Escape");
      await expect(dialog).toHaveCount(0);
      await expect(use).toBeFocused();
    });

    test(`fits every width after a revision conflict in ${locale} ${theme}`, async ({
      page,
    }) => {
      const names = copy[locale];
      await setPreferences(page, locale, theme);
      await openResult(page);

      const use = page.getByRole("button", { name: names.use });
      await use.click();
      await page.getByRole("button", { name: names.confirm }).focus();
      await page.keyboard.press("Enter");
      await expect(page.getByRole("dialog")).toHaveCount(0);
      await expect(page.getByText(names.changed)).toBeVisible();
      await expect(
        page.getByRole("link", { name: names.review }),
      ).toBeVisible();
      await expect(use).toBeVisible();
      await expectFits(page);
    });
  }
});
