import { expect, test, type Page } from "@playwright/test";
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
  },
  en: {
    heading: "Agent Mode limits",
    individual: "Individual runs per account",
    group: "Shared runs per group",
    denied: "Administrator access required",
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

/** Signs in and serves the limits, in English unless the test says otherwise. */
async function prepare(
  page: Page,
  { role = "admin", locale = "en" as "vi" | "en", theme = "light" } = {},
) {
  await setPreferences(page, locale, theme as "light" | "dark");
  await mockSignedIn(page, role);
  await page.route(`${API}/admin/agent-usage-limits`, (route) =>
    route.fulfill({ json: limits }),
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
  const count = await controls(page).count();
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
