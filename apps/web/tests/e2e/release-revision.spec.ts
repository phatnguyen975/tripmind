import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  expectNoDialogOverflow,
  expectNoOverflow,
  setPreferences,
} from "./support/browserChecks.ts";

const API = "http://127.0.0.1:8080";
/** The web revision, which playwright.config.ts gives the dev server. */
const WEB = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903";
const OTHER = "e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4";

const widths = [320, 390, 768, 1024, 1440];
const themes = ["system", "light", "dark"] as const;
const states = ["matched", "mismatch", "unavailable"] as const;

const copy = {
  vi: {
    trigger: "Phiên bản 07f990ef",
    badge: "Lệch",
    title: "Thông tin phiên bản triển khai",
    close: "Đóng",
    credits: "Ghi công",
    matched: "Khớp",
    mismatch: "Lệch phiên bản",
    unavailable: "API không khả dụng",
    copy: "Sao chép",
    copied: "Đã sao chép",
    recheck: "Kiểm tra lại API",
  },
  en: {
    trigger: "Build 07f990ef",
    badge: "Mismatch",
    title: "Deployed revision details",
    close: "Close",
    credits: "Credits",
    matched: "Matched",
    mismatch: "Mismatch",
    unavailable: "API unavailable",
    copy: "Copy",
    copied: "Copied",
    recheck: "Recheck API",
  },
} as const;

async function serve(page: Page, state: (typeof states)[number]) {
  await page.route(`${API}/accounts/session/renewal`, (route) =>
    route.fulfill({
      status: 401,
      contentType: "application/problem+json",
      json: {
        type: "urn:tripmind:problem:renewal-rejected",
        title: "Sign in again",
        status: 401,
        detail: "No active session",
      },
    }),
  );
  const apiVersion = state === "mismatch" ? "0.2.0" : "0.1.0";
  const revision = state === "matched" ? WEB : OTHER;
  await page.route(`${API}/version`, (route) =>
    state === "unavailable"
      ? route.fulfill({ status: 500 })
      : route.fulfill({
          json: {
            apiVersion,
            revision,
            shortRevision: revision.slice(0, 8),
            builtAt: "2026-12-19T12:20:00Z",
          },
        }),
  );
}

async function expectTouchTarget(target: Locator) {
  const box = (await target.boundingBox())!;
  expect(box.width).toBeGreaterThanOrEqual(44);
  expect(box.height).toBeGreaterThanOrEqual(44);
}

// Every state runs at every width; locale and theme rotate with the width, so
// each state also covers both locales and all three themes.
for (const [index, width] of widths.entries()) {
  const locale = index % 2 === 0 ? "vi" : "en";
  const theme = themes[index % themes.length]!;
  const text = copy[locale];

  for (const state of states) {
    test(`shows a ${state} revision at ${width}px in ${locale}, ${theme}`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 800 });
      // A dark system preference tells "system" apart from "light".
      await page.emulateMedia({ colorScheme: "dark" });
      await page.addInitScript(
        ([language, preference]) => {
          localStorage.setItem("tripmind-locale", language!);
          localStorage.setItem("tripmind-theme", preference!);
        },
        [locale, theme],
      );
      await serve(page, state);
      await page.goto("/credits");

      const footer = page.getByRole("contentinfo");
      const trigger = footer.getByRole("button", {
        name: new RegExp(`^${text.trigger}`),
      });
      await expect(trigger).toBeVisible();
      await expect(trigger).toHaveAccessibleName(
        state === "mismatch" ? `${text.trigger} ${text.badge}` : text.trigger,
      );
      await expectTouchTarget(trigger);
      await expectTouchTarget(footer.getByRole("link", { name: text.credits }));

      await trigger.click();
      const dialog = page.getByRole("dialog", { name: text.title });
      await expect(
        dialog.getByText(text[state], { exact: true }),
      ).toBeVisible();
      const close = dialog.getByRole("button", { name: text.close });
      await expectTouchTarget(close);
      // Close shares the title's row, as in the approved prototype.
      const title = (await dialog.getByRole("heading").boundingBox())!;
      expect((await close.boundingBox())!.y).toBeLessThan(
        title.y + title.height,
      );

      const box = (await dialog.boundingBox())!;
      expect(box.x).toBeGreaterThanOrEqual(0);
      expect(box.y).toBeGreaterThanOrEqual(0);
      expect(box.x + box.width).toBeLessThanOrEqual(width);
      expect(
        await page.evaluate(
          () => document.documentElement.scrollWidth <= window.innerWidth,
        ),
      ).toBe(true);
      expect((await new AxeBuilder({ page }).analyze()).violations).toEqual([]);

      await page.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await expect(trigger).toBeFocused();
      await expect(trigger).toHaveAttribute("aria-expanded", "false");
    });
  }
}

for (const locale of ["vi", "en"] as const) {
  test(`reflows at 320px with text at 200% in ${locale}`, async ({ page }) => {
    const text = copy[locale];
    await page.setViewportSize({ width: 320, height: 800 });
    await setPreferences(page, locale, "light");
    // The mismatch chip makes this the widest trigger.
    await serve(page, "mismatch");
    await page.goto("/credits");
    const trigger = page.getByRole("contentinfo").getByRole("button", {
      name: `${text.trigger} ${text.badge}`,
    });
    await expect(trigger).toBeVisible();
    await page.addStyleTag({ content: "html { font-size: 200%; }" });
    await expectNoOverflow(page);

    await trigger.click();
    await expect(page.getByRole("dialog", { name: text.title })).toBeVisible();
    await expectNoOverflow(page);
    await expectNoDialogOverflow(page);
  });
}

test.describe("Copy and Recheck", () => {
  test.use({ permissions: ["clipboard-read", "clipboard-write"] });

  for (const width of [320, 1440]) {
    for (const locale of ["vi", "en"] as const) {
      test(`copies full revisions at ${width}px in ${locale}`, async ({
        page,
      }) => {
        const text = copy[locale];
        await page.setViewportSize({ width, height: 800 });
        await setPreferences(page, locale, "light");
        // Two different SHAs tell the two Copy buttons apart.
        await serve(page, "mismatch");
        await page.goto("/credits");
        await page
          .getByRole("contentinfo")
          .getByRole("button", { name: `${text.trigger} ${text.badge}` })
          .click();
        const dialog = page.getByRole("dialog", { name: text.title });
        await expect(
          dialog.getByText(text.mismatch, { exact: true }),
        ).toBeVisible();
        await expectTouchTarget(
          dialog.getByRole("button", { name: text.recheck }),
        );

        for (const [term, sha] of [
          ["Web bundle", WEB],
          ["Backend API", OTHER],
        ] as const) {
          const button = dialog.getByRole("button", {
            name: `${text.copy} ${term}`,
          });
          await expectTouchTarget(button);
          await button.click();
          const pressed = dialog.getByRole("button", {
            name: `${text.copied} ${term}`,
          });
          await expect(pressed).toBeVisible();
          await expectTouchTarget(pressed);
          expect(
            await page.evaluate(() => navigator.clipboard.readText()),
          ).toBe(sha);
        }

        await expectNoOverflow(page);
        await expectNoDialogOverflow(page);
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );
      });
    }
  }
});
