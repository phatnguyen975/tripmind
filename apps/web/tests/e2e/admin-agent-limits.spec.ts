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
    save: "Lưu lượt cá nhân",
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
    save: "Save individual runs",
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

/**
 * Signs in and serves the page, in English unless the test says otherwise.
 * Saved changes are kept for the page. With `elsewhere`, another
 * administrator changes the limit just before the first save.
 */
async function prepare(
  page: Page,
  {
    role = "admin",
    locale = "en" as "vi" | "en",
    theme = "light",
    elsewhere = false,
  } = {},
) {
  await setPreferences(page, locale, theme as "light" | "dark");
  await mockSignedIn(page, role);
  const stored = structuredClone(limits);
  const recorded = structuredClone(changes);
  const apply = (scope: "individual" | "group", dailyLimit: number) => {
    const current = stored[scope];
    recorded.unshift({
      ...changes[0]!,
      changeId: `9a8b7c6d-5e4f-4a3b-8c2d-10000000000${current.revision}`,
      scope,
      previousLimit: current.dailyLimit,
      newLimit: dailyLimit,
      revision: current.revision + 1,
    });
    stored[scope] = {
      ...current,
      dailyLimit,
      revision: current.revision + 1,
    };
  };
  let pending = elsewhere;
  // The footer's revision read; unmocked, it would log a console error.
  await page.route(`${API}/version`, (route) =>
    route.fulfill({
      json: {
        apiVersion: "0.1.0",
        revision: "dev",
        shortRevision: "dev",
        builtAt: null,
      },
    }),
  );
  await page.route(`${API}/admin/agent-usage-limits`, (route) =>
    route.fulfill({ json: stored }),
  );
  await page.route(`${API}/admin/agent-usage-limits/*`, (route) => {
    const scope = route.request().url().endsWith("group")
      ? "group"
      : "individual";
    const body = route.request().postDataJSON() as {
      dailyLimit: number;
      revision: number;
    };
    if (pending) {
      pending = false;
      apply(scope, 7);
    }
    const current = stored[scope];
    if (body.revision !== current.revision) {
      return route.fulfill({
        status: 409,
        contentType: "application/problem+json",
        json: {
          type: "urn:tripmind:problem:agent-usage-limit-revision-stale",
          title: "This limit changed elsewhere",
          status: 409,
          detail: "Review the current limit before changing it again.",
          currentLimit: current,
        },
      });
    }
    if (body.dailyLimit !== current.dailyLimit) apply(scope, body.dailyLimit);
    return route.fulfill({ json: stored[scope] });
  });
  await page.route(
    (url) => url.pathname === "/admin/agent-usage-limit-changes",
    (route) => {
      const query = new URL(route.request().url()).searchParams;
      const scope = query.get("scope");
      const matching = recorded.filter(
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
  options: {
    role?: string;
    locale?: "vi" | "en";
    theme?: string;
    elsewhere?: boolean;
  } = {},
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
  // A field and a scrollable region are Tab stops too.
  const count =
    (await controls(page).count()) +
    (await page.locator("input:visible").count()) +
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
    const revealed = rows.nth(6).getByRole("rowheader");
    await expect(revealed).toBeFocused();
    await expect(revealed).not.toHaveCSS("outline-style", "none");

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

  test("replays the save, unchanged and conflict flows without errors", async ({
    page,
  }) => {
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    page.on("console", (message) => {
      if (message.type() === "error") errors.push(message.text());
    });
    await open(page);
    const card = cards(page)[0]!;
    const field = card.getByRole("textbox", { name: "Runs per day" });
    const status = card.getByRole("status");
    const rows = historyTable(page).getByRole("row");

    await field.fill("9");
    await field.press("Enter");
    await expect(status).toHaveText(
      "Saved: 8 → 9. It applies to the next starts immediately.",
    );
    await expect(status).toBeFocused();
    await expect(field).toHaveValue("9");
    await expect(card.getByText(/Revision 3/)).toBeVisible();
    await expect(rows.nth(1)).toContainText("8 → 9");

    await card.getByRole("button", { name: text.en.save }).click();
    await expect(status).toHaveText(
      "Individual is still 9. No change was recorded.",
    );
    await expect(status).toBeFocused();
    await expect(rows.nth(1)).toContainText("8 → 9");
    expect(errors).toEqual([]);
  });

  test("replays a conflict and keeps the entry", async ({ page }) => {
    const errors: string[] = [];
    page.on("pageerror", (error) => errors.push(error.message));
    page.on("console", (message) => {
      // Chromium reports the expected 409 itself as a failed resource.
      const expected = message.text().includes("status of 409");
      if (message.type() === "error" && !expected) errors.push(message.text());
    });
    await open(page, { elsewhere: true });
    const card = cards(page)[0]!;
    const field = card.getByRole("textbox", { name: "Runs per day" });

    await field.fill("9");
    await field.press("Enter");
    const alert = card.getByRole("alert");
    await expect(alert).toContainText("it is now 7 (revision 3)");
    await expect(alert).toBeFocused();
    await expect(field).toHaveValue("9");
    await expect(card.getByText(/Revision 3/)).toBeVisible();
    await expectNoViolations(page);
    expect(errors).toEqual([]);
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`passes axe after a refused entry in ${locale} ${theme}`, async ({
      page,
    }) => {
      await open(page, { locale, theme });
      const card = cards(page, locale)[0]!;
      const field = card.getByRole("textbox");
      await field.fill("101");
      await field.press("Enter");
      await expect(field).toHaveAttribute("aria-invalid", "true");
      await expect(field).toBeFocused();
      await expectNoViolations(page);
    });
  }

  /** Saves 0 on the individual card, which asks for confirmation. */
  async function saveZero(page: Page, locale: "vi" | "en" = "en") {
    const card = cards(page, locale)[0]!;
    await card.getByRole("textbox").fill("0");
    await card.getByRole("textbox").press("Enter");
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    return { card, dialog };
  }

  for (const [locale, theme, save] of [
    ["vi", "light", text.vi.save],
    ["en", "dark", text.en.save],
  ] as const) {
    test(`keeps focus in the pause dialog and passes axe in ${locale} ${theme}`, async ({
      page,
    }) => {
      await open(page, { locale, theme });
      const { card, dialog } = await saveZero(page, locale);
      const buttons = dialog.getByRole("button");
      await expect(buttons).toHaveCount(3);
      // Cancel is the second button, after the close icon.
      await expect(buttons.nth(1)).toBeFocused();
      await expectNoViolations(page);
      for (let step = 0; step < 6; step++) {
        await page.keyboard.press("Tab");
        expect(
          await dialog.evaluate((node) =>
            node.contains(document.activeElement),
          ),
        ).toBe(true);
      }

      await page.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await expect(card.getByRole("button", { name: save })).toBeFocused();
      await expect(card.getByText("8", { exact: true })).toBeVisible();
    });
  }

  test("pauses a scope after confirmation", async ({ page }) => {
    await open(page);
    const { card, dialog } = await saveZero(page);
    await dialog.getByRole("button", { name: "Pause individual runs" }).click();

    const status = card.getByRole("status");
    await expect(status).toContainText("Saved: 8 → 0.");
    await expect(status).toBeFocused();
    await expect(card.getByText("Paused", { exact: true })).toBeVisible();
    await expect(historyTable(page).getByRole("row").nth(1)).toContainText(
      "8 → 0",
    );
  });

  test("opens the pause dialog without animation under reduced motion", async ({
    page,
  }) => {
    await page.emulateMedia({ reducedMotion: "reduce" });
    await open(page);
    const { dialog } = await saveZero(page);
    expect(
      await dialog.evaluate(
        (node) =>
          node.getAnimations({ subtree: true }).length +
          Number(getComputedStyle(node).animationName !== "none"),
      ),
    ).toBe(0);
  });

  test.describe("by touch on a small screen", () => {
    test.use({ viewport: { width: 320, height: 480 }, hasTouch: true });

    test("keeps the dialog text and actions reachable", async ({ page }) => {
      await open(page);
      const { card, dialog } = await saveZero(page);
      await expectNoOverflow(page);
      for (const part of [
        dialog.getByRole("heading"),
        dialog.getByText(/every new individual Agent Mode run/),
        dialog.getByRole("button", { name: "Cancel" }),
        dialog.getByRole("button", { name: "Pause individual runs" }),
      ]) {
        await part.scrollIntoViewIfNeeded();
        await expect(part).toBeInViewport({ ratio: 1 });
      }

      await dialog.getByRole("button", { name: "Cancel" }).tap();
      await expect(dialog).toBeHidden();
      await card.getByRole("button", { name: text.en.save }).tap();
      await dialog.getByRole("button", { name: "Pause individual runs" }).tap();
      await expect(card.getByRole("status")).toContainText("Saved: 8 → 0.");
    });
  });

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
