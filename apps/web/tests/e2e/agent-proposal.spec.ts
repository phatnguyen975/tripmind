import { expect, test, type Page } from "@playwright/test";
import {
  placeId,
  proposal,
  proposalRun,
  proposalSession,
  shortfallOutcome,
  travelers,
} from "../support/proposalFixtures.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
  type Locale,
} from "./support/browserChecks.js";
import {
  mockPlanner,
  mockSession,
  plannerSessionId,
} from "./support/planMocks.js";

const routePath = `/plans/${plannerSessionId}/agent`;
const widths = [320, 390, 767, 768, 1023, 1024, 1440];

const copy = {
  vi: {
    list: "Địa điểm đề xuất",
    summary: "Tổng quan đề xuất",
    details: "Chi tiết Bảo tàng Chứng tích Chiến tranh",
    openPlanner: "Mở kế hoạch để đổi thông tin hoặc chỉnh lịch",
    traveler: /^Điểm cho/,
  },
  en: {
    list: "Suggested places",
    summary: "Proposal summary",
    details: "Details for War Remnants Museum",
    openPlanner: "Open the planner to change trip details or edit stops",
    traveler: /^Scores for/,
  },
} as const;

interface Sets {
  pinnedPlaceIds: string[];
  removedPlaceIds: string[];
}

async function openProposal(
  page: Page,
  { kind, sets }: { kind: "complete" | "partial"; sets?: Sets },
) {
  const complete = kind === "complete";
  const people = travelers(complete ? 20 : 3);
  await mockPlanner(page);
  await mockSession(page, proposalSession(people));
  await page.route(/\/agent-runs\/[0-9a-f-]{36}$/, (route) =>
    route.fulfill({
      json: proposalRun(
        complete
          ? {}
          : {
              state: "limited",
              selectionRevision: null,
              outcome: shortfallOutcome,
            },
      ),
    }),
  );
  // The saved selection lives here, so a reload reads what was written.
  let saved = {
    selectionRevision: 1,
    pinnedPlaceIds: [] as string[],
    removedPlaceIds: [] as string[],
    confirmed: false,
    ...sets,
  };
  await page.route(/\/agent-runs\/[0-9a-f-]{36}\/proposal$/, (route) => {
    const body = proposal(people, { kind, count: complete ? 12 : 3 });
    if (body.selection) body.selection = saved;
    return route.fulfill({ json: body });
  });
  await page.route(/\/agent-runs\/[0-9a-f-]{36}\/selection$/, (route) => {
    const sent = route.request().postDataJSON() as typeof saved;
    saved = {
      ...sent,
      selectionRevision: sent.selectionRevision + 1,
      confirmed: false,
    };
    return route.fulfill({ json: saved });
  });
  await page.goto(routePath);
}

/** Stacked below 1024 CSS px, candidates and summary side by side from it. */
async function expectLayout(page: Page, locale: Locale, width: number) {
  const list = await page
    .getByRole("list", { name: copy[locale].list })
    .boundingBox();
  const summary = await page
    .getByRole("complementary", { name: copy[locale].summary })
    .boundingBox();
  if (width < 1024) {
    expect(summary!.y).toBeGreaterThanOrEqual(list!.y + list!.height);
  } else {
    expect(summary!.x).toBeGreaterThanOrEqual(list!.x + list!.width);
  }
}

test.describe("Agent proposal", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    for (const kind of ["complete", "partial"] as const) {
      const name = kind === "complete" ? "20-traveler" : "partial";
      test(`fits every width without axe violations with a ${name} proposal in ${locale} ${theme}`, async ({
        page,
      }) => {
        await setPreferences(page, locale, theme);
        await openProposal(page, { kind });
        const list = page.getByRole("list", { name: copy[locale].list });
        await expect(list.getByRole("listitem")).toHaveCount(
          kind === "complete" ? 12 : 3,
        );
        if (kind === "partial") {
          await expect(
            page.getByRole("link", { name: copy[locale].openPlanner }),
          ).toBeVisible();
        }
        await expectNoSeriousViolations(page);
        for (const width of widths) {
          await page.setViewportSize({ width, height: 900 });
          await expect(list).toBeVisible();
          await expectNoOverflow(page);
          await expectLayout(page, locale, width);
        }
      });
    }

    test(`has no axe violations with the details dialog open in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await page.setViewportSize({ width: 320, height: 700 });
      await openProposal(page, { kind: "complete" });
      const trigger = page.getByRole("button", { name: copy[locale].details });
      await trigger.focus();
      await page.keyboard.press("Enter");
      const dialog = page.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(20);
      await expectNoSeriousViolations(page);
      await expectNoOverflow(page);
      await page.keyboard.press("Escape");
      await expect(dialog).toHaveCount(0);
      await expect(trigger).toBeFocused();
    });
  }

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    const names = {
      vi: {
        pin: "Ghim Bảo tàng Chứng tích Chiến tranh",
        remove: "Loại Phố đi bộ Nguyễn Huệ",
        restore: "Khôi phục Phố đi bộ Nguyễn Huệ",
        removed: "Đã loại (1)",
      },
      en: {
        pin: "Pin War Remnants Museum",
        remove: "Remove Nguyen Hue Walking Street",
        restore: "Restore Nguyen Hue Walking Street",
        removed: "Removed (1)",
      },
    }[locale];

    test(`fits every width without axe violations with pinned and removed cards in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await openProposal(page, {
        kind: "complete",
        sets: {
          pinnedPlaceIds: [placeId(0)],
          removedPlaceIds: [placeId(1)],
        },
      });
      await expect(
        page.getByRole("button", { name: names.restore }),
      ).toBeVisible();
      await expectNoSeriousViolations(page);
      for (const width of widths) {
        await page.setViewportSize({ width, height: 900 });
        await expectNoOverflow(page);
        await expectLayout(page, locale, width);
      }
    });

    test(`pins and removes by keyboard and keeps the choice on reload in ${locale}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await openProposal(page, { kind: "complete" });

      const pin = page.getByRole("button", { name: names.pin });
      await pin.focus();
      await page.keyboard.press("Enter");
      await expect(pin).toHaveAttribute("aria-pressed", "true");
      await expect(pin).toBeFocused();

      await page.getByRole("button", { name: names.remove }).focus();
      await page.keyboard.press("Enter");
      const restore = page.getByRole("button", { name: names.restore });
      await expect(restore).toBeFocused();

      await page.reload();
      await expect(restore).toBeVisible();
      await expect(pin).toHaveAttribute("aria-pressed", "true");
      await expect(
        page.getByRole("list", { name: names.removed }),
      ).toBeVisible();
    });
  }

  test("reaches the twentieth traveler by keyboard inside the viewport", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 320, height: 640 });
    await openProposal(page, { kind: "complete" });
    const selector = page.getByRole("combobox", { name: copy.vi.traveler });
    await selector.focus();
    await page.keyboard.press("Enter");
    const options = page.getByRole("listbox");
    await expect(options).toBeVisible();
    const box = (await options.boundingBox())!;
    expect(box.y).toBeGreaterThanOrEqual(0);
    expect(box.y + box.height).toBeLessThanOrEqual(640);
    await page.keyboard.press("End");
    await expect(page.getByRole("option", { name: "Khách 20" })).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(selector).toContainText("Khách 20");
  });
});
