import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
} from "./support/browserChecks.ts";
import { mockSignedIn } from "./support/publishingMocks.ts";

const API = "http://127.0.0.1:8080";
const path = "/admin/agent-limits";
const widths = [320, 390, 767, 768, 1024, 1440];

const text = {
  vi: {
    heading: "Giới hạn Agent Mode",
    individual: "Lượt cá nhân mỗi tài khoản",
    group: "Lượt dùng chung mỗi nhóm",
    denied: "Cần quyền quản trị",
    history: "Lịch sử thay đổi",
    table: "Bảng lịch sử thay đổi giới hạn",
    filter: /^Phạm vi/,
    filterLabel: "Phạm vi",
    showMore: "Xem thêm",
  },
  en: {
    heading: "Agent Mode limits",
    individual: "Individual runs per account",
    group: "Shared runs per group",
    denied: "Administrator access required",
    history: "Change history",
    table: "Limit change history table",
    filter: /^Scope/,
    filterLabel: "Scope",
    showMore: "Show more",
  },
};

/** A changed individual limit and a paused group limit: two chip tones. */
const limits = {
  individual: {
    scope: "individual",
    dailyLimit: 8,
    defaultLimit: 5,
    isDefault: false,
    revision: 2,
    lastChangedAt: "2026-12-20T02:15:00Z",
  },
  group: {
    scope: "group",
    dailyLimit: 0,
    defaultLimit: 10,
    isDefault: false,
    revision: 4,
    lastChangedAt: "2026-12-20T17:00:00Z",
  },
};

/** Six changes, newest first, so that **Show more** has a second page. */
const changes = [1, 2, 3, 4, 5, 6].map((n) => ({
  changeId: `9a8b7c6d-5e4f-4a3b-8c2d-00000000000${n}`,
  scope: n % 2 === 0 ? "group" : "individual",
  previousLimit: 20 + n,
  newLimit: 19 + n,
  revision: 8 - n,
  changedAt: `2026-12-${21 - n}T02:15:00Z`,
  changedBy: {
    accountId: "0c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f",
    displayName: "Nguyễn Thị Quản Trị Viên",
  },
}));

/** Signs in and serves the page, in English unless the test says otherwise. */
async function prepare(
  page: Page,
  { role = "admin", locale = "en" as "vi" | "en", theme = "light" } = {},
) {
  await setPreferences(page, locale, theme as "light" | "dark");
  await mockSignedIn(page, role);
  await page.route(`${API}/admin/agent-usage-limits`, (route) =>
    route.fulfill({ json: limits }),
  );
  await page.route(
    (url) => url.pathname === "/admin/agent-usage-limit-changes",
    (route) => {
      const query = new URL(route.request().url()).searchParams;
      const scope = query.get("scope");
      const matching = changes.filter(
        (item) => scope === null || item.scope === scope,
      );
      const start = query.has("cursor") ? 5 : 0;
      return route.fulfill({
        json: {
          items: matching.slice(start, start + 5),
          nextCursor: matching.length > start + 5 ? "c5" : null,
        },
      });
    },
  );
}

async function open(
  page: Page,
  options: { role?: string; locale?: "vi" | "en"; theme?: string } = {},
) {
  const { role = "admin", locale = "en" } = options;
  await prepare(page, options);
  await page.goto(path);
  const name = role === "admin" ? text[locale].individual : text[locale].denied;
  await expect(page.getByRole("heading", { name })).toBeVisible();
}

const cards = (page: Page, locale: "vi" | "en" = "en") => [
  page.getByRole("region", { name: text[locale].individual }),
  page.getByRole("region", { name: text[locale].group }),
];

const historyTable = (page: Page, locale: "vi" | "en" = "en") =>
  page.getByRole("region", { name: text[locale].table });

/** The number of lines that `phrase` of the element's text occupies. */
function linesOf(element: Locator, phrase: string) {
  return element.evaluate((node, phrase) => {
    const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
    const texts: Text[] = [];
    while (walker.nextNode()) texts.push(walker.currentNode as Text);
    const all = texts.map((part) => part.data).join("");
    const start = all.replaceAll("\u00a0", " ").indexOf(phrase);
    const tops = new Set<number>();
    let offset = 0;
    for (const part of texts) {
      for (let at = 0; at < part.length; at++, offset++) {
        const inside =
          start >= 0 && offset >= start && offset < start + phrase.length;
        if (!inside || /\s/.test(part.data[at]!)) continue;
        const range = document.createRange();
        range.setStart(part, at);
        range.setEnd(part, at + 1);
        tops.add(Math.round(range.getBoundingClientRect().top));
      }
    }
    return tops.size;
  }, phrase);
}

/** Every link and button that takes a pointer, but the hidden skip link. */
const controls = (page: Page) =>
  page.locator("a[href]:not(.tm-skip-link):visible, button:visible");

async function expectLargeTargets(page: Page) {
  for (const control of await controls(page).all()) {
    const box = (await control.boundingBox())!;
    const name = await control.evaluate(
      (node) => node.getAttribute("aria-label") ?? node.textContent,
    );
    expect(box.width, `width of ${name}`).toBeGreaterThanOrEqual(44);
    expect(box.height, `height of ${name}`).toBeGreaterThanOrEqual(44);
  }
}

/** Tabs from the start of the page over every control. */
async function expectVisibleFocus(page: Page) {
  // A scrollable region is a Tab stop too.
  const count =
    (await controls(page).count()) +
    (await page.locator('[role="region"][tabindex="0"]:visible').count());
  // The skip link comes before the counted controls.
  for (let step = 0; step <= count; step++) {
    await page.keyboard.press("Tab");
    const focus = await page.evaluate(() => {
      const node = document.activeElement!;
      return {
        name: node.getAttribute("aria-label") ?? node.textContent,
        outline: getComputedStyle(node).outlineStyle,
      };
    });
    expect(focus.outline, `focus outline of ${focus.name}`).not.toBe("none");
  }
}

test.describe("Admin Agent Mode limits", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`page and access state pass axe in ${locale} ${theme}`, async ({
      page,
    }) => {
      await open(page, { locale, theme });
      for (const card of cards(page, locale)) await expect(card).toBeVisible();
      await expect(historyTable(page, locale)).toBeVisible();
      await expectNoViolations(page);

      await page.unroute("**/accounts/session/renewal");
      await open(page, { role: "member", locale, theme });
      await expectNoViolations(page);
    });
  }

  test("reflows at every width with stacked or side-by-side cards", async ({
    page,
  }) => {
    await open(page);
    await expect(historyTable(page)).toBeVisible();
    const [individual, group] = cards(page);
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectLargeTargets(page);
      const first = (await individual!.boundingBox())!;
      const second = (await group!.boundingBox())!;
      expect(first.y === second.y, `side by side at ${width}px`).toBe(
        width >= 768,
      );
    }
  });

  test("keeps the access state usable at every width and by keyboard", async ({
    page,
  }) => {
    await open(page, { role: "member" });
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      await expectLargeTargets(page);
    }
    await expectVisibleFocus(page);
  });

  test("shows keyboard focus on every control of the page", async ({
    page,
  }) => {
    await open(page);
    await expect(historyTable(page)).toBeVisible();
    await expectVisibleFocus(page);
  });

  test("loses nothing at 320 CSS px with text at 200%", async ({ page }) => {
    await page.setViewportSize({ width: 320, height: 900 });
    await open(page);
    await page.addStyleTag({ content: "html { font-size: 200%; }" });
    await expectNoOverflow(page);
    for (const card of cards(page)) {
      await expect(card.getByText(/Revision/)).toBeVisible();
    }
    await expect(
      page.getByRole("link", { name: text.en.heading }),
    ).toBeVisible();
    await expectLargeTargets(page);
  });

  test("shows the history as a table from 768 CSS px and stacked below", async ({
    page,
  }) => {
    await open(page);
    const region = historyTable(page);
    const row = region.getByRole("row").filter({ hasText: "21 → 20" });
    const time = row.getByRole("rowheader");
    const scope = row.getByRole("cell").first();
    const label = scope.getByText("Scope", { exact: true });
    for (const width of widths) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      const table = width >= 768;
      const first = (await time.boundingBox())!;
      const second = (await scope.boundingBox())!;
      expect(first.y === second.y, `one row at ${width}px`).toBe(table);
      await expect(label).toBeVisible({ visible: !table });
    }
    await region.focus();
    await expect(region).toBeFocused();
  });

  for (const locale of ["vi", "en"] as const) {
    test(`keeps the heading and scope filter on one row in ${locale}`, async ({
      page,
    }) => {
      await open(page, { locale });
      const heading = page.getByRole("heading", { name: text[locale].history });
      const filter = page.getByRole("combobox", { name: text[locale].filter });
      const label = page
        .getByRole("region", { name: text[locale].history })
        .locator("span", { hasText: text[locale].filterLabel })
        .first();
      for (const width of [390, 768, 1280]) {
        await page.setViewportSize({ width, height: 900 });
        expect(
          await linesOf(label, text[locale].filterLabel),
          `lines of the filter label at ${width}px`,
        ).toBe(1);
        const title = (await heading.boundingBox())!;
        const trigger = (await filter.boundingBox())!;
        expect(
          Math.abs(
            title.y + title.height / 2 - (trigger.y + trigger.height / 2),
          ),
          `centre lines at ${width}px`,
        ).toBeLessThanOrEqual(1);
      }
    });
  }

  test("pages and filters the history with the keyboard", async ({ page }) => {
    await open(page);
    const rows = historyTable(page).getByRole("row");
    await expect(rows).toHaveCount(6);

    const more = page.getByRole("button", { name: text.en.showMore });
    await more.focus();
    await page.keyboard.press("Enter");
    await expect(rows).toHaveCount(7);
    await expect(more).toBeHidden();

    const filter = page.getByRole("combobox", { name: text.en.filter });
    await filter.focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("option", { name: "All" })).toBeFocused();
    for (const name of ["Individual", "Group"]) {
      await page.keyboard.press("ArrowDown");
      await expect(page.getByRole("option", { name })).toBeFocused();
    }
    await page.keyboard.press("Enter");
    await expect(rows).toHaveCount(4);
    await expect(filter).toBeFocused();
    await expect(filter).toContainText("Group");
  });

  for (const [locale, start, date] of [
    ["vi", "09:15 ngày", "20/12/2026"],
    ["en", "09:15 on", "20 Dec 2026"],
  ] as const) {
    test(`breaks a time only between the time and the date in ${locale}`, async ({
      page,
    }) => {
      await open(page, { locale });
      const card = cards(page, locale)[0]!;
      const cell = historyTable(page, locale).getByRole("rowheader").first();
      for (const width of [320, 768, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        for (const place of [card, cell]) {
          expect(await linesOf(place, `${start} ${date}`)).toBe(1);
        }
      }

      await page.setViewportSize({ width: 320, height: 900 });
      await page.addStyleTag({ content: "html { font-size: 200%; }" });
      await expectNoOverflow(page);
      for (const place of [card, cell]) {
        expect(await linesOf(place, start)).toBe(1);
        expect(await linesOf(place, date)).toBe(1);
      }
    });
  }

  test("opens from the navigation and focuses the heading", async ({
    page,
  }) => {
    await prepare(page);
    await page.goto("/credits");

    const link = page.getByRole("link", { name: text.en.heading });
    await expect(link).toHaveAttribute("href", path);
    await link.click();

    await expect(
      page.getByRole("heading", { level: 1, name: text.en.heading }),
    ).toBeFocused();
    await expect(page).toHaveTitle(`${text.en.heading} · TripMind`);
  });
});
