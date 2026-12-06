import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { installPlaceApi } from "./support/placeApi.ts";

const sources = [
  ["OpenStreetMap", "https://www.openstreetmap.org/copyright"],
  ["Wikimedia Commons", "https://commons.wikimedia.org/"],
  ["Open-Meteo", "https://open-meteo.com/"],
] as const;

const titles = { vi: "Ghi công", en: "Credits" } as const;

function creditsFooterLink(page: Page, name = "Ghi công") {
  return page.getByRole("contentinfo").getByRole("link", { name });
}

async function expectCredits(page: Page, title = "Ghi công") {
  const main = page.getByRole("main");
  await expect(page).toHaveURL(/\/credits$/);
  await expect(page).toHaveTitle(`${title} · TripMind`);
  await expect(
    main.getByRole("heading", { level: 1, name: title }),
  ).toBeFocused();

  for (const [name, url] of sources) {
    const link = main.getByRole("link", { name });
    await expect(link).toBeVisible();
    await expect(link).toHaveAttribute("href", url);
  }
}

async function expectNoHorizontalOverflow(page: Page) {
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
}

test.beforeEach(async ({ page }) => {
  await installPlaceApi(page);
});

test("opens all credits from the signed-out Discover footer", async ({
  page,
}) => {
  await page.goto("/places");
  await expect(
    page.getByRole("heading", { level: 1, name: "Khám phá địa điểm" }),
  ).toBeVisible();

  const footerLink = creditsFooterLink(page);
  await expect(footerLink).toHaveAttribute("href", "/credits");
  await footerLink.click();
  await expectCredits(page);
});

test("opens and reloads /credits directly in a signed-out context", async ({
  page,
}) => {
  await page.goto("/credits");
  await expectCredits(page);
  await page.reload();
  await expectCredits(page);
});

for (const locale of ["vi", "en"] as const) {
  for (const theme of ["light", "dark"] as const) {
    test(`supports ${locale} and ${theme} with keyboard focus, axe and reflow`, async ({
      page,
    }) => {
      const title = titles[locale];
      await page.addInitScript(
        ([language, colorScheme]) => {
          localStorage.setItem("tripmind-locale", language);
          localStorage.setItem("tripmind-theme", colorScheme);
        },
        [locale, theme],
      );
      await page.setViewportSize({ width: 390, height: 720 });
      await page.goto("/credits");
      await expectCredits(page, title);
      await expect(page.locator("html")).toHaveAttribute("lang", locale);
      await expect(page.locator("html")).toHaveCSS("color-scheme", theme);

      const main = page.getByRole("main");
      for (const [name] of sources) {
        await page.keyboard.press("Tab");
        const link = main.getByRole("link", { name });
        await expect(link).toBeFocused();
        await expect(link).toHaveCSS("outline-style", "solid");
        await expect(link).toHaveCSS("outline-width", "3px");
      }
      await page.keyboard.press("Tab");
      await expect(
        main.getByRole("link", {
          name: locale === "vi" ? "Về trang khám phá" : "Back to Discover",
        }),
      ).toBeFocused();
      await page.keyboard.press("Tab");
      const footerLink = creditsFooterLink(page, title);
      await expect(footerLink).toBeFocused();
      await expect(footerLink).toHaveCSS("outline-style", "solid");
      await expect(footerLink).toHaveCSS("outline-width", "3px");

      const { violations } = await new AxeBuilder({ page })
        .withTags([
          "wcag2a",
          "wcag2aa",
          "wcag21a",
          "wcag21aa",
          "wcag22a",
          "wcag22aa",
        ])
        .analyze();
      expect(violations).toEqual([]);

      for (const width of [320, 390, 639, 640, 641, 768, 1024, 1440]) {
        await page.setViewportSize({ width, height: 720 });
        await expectNoHorizontalOverflow(page);
      }

      await page.setViewportSize({ width: 320, height: 480 });
      await page.evaluate(() => {
        document.documentElement.style.fontSize = "200%";
      });
      await expectNoHorizontalOverflow(page);
      for (const [name] of sources) {
        await expect(main.getByRole("link", { name })).toBeVisible();
      }
      await expect(footerLink).toBeVisible();
    });
  }
}

test.describe("with touch and reduced motion", () => {
  test.use({
    hasTouch: true,
    isMobile: true,
    reducedMotion: "reduce",
    viewport: { width: 390, height: 667 },
  });

  test("opens Credits from the Discover footer", async ({ page }) => {
    await page.goto("/places");
    await creditsFooterLink(page).tap();
    await expectCredits(page);
    await expect(page.locator("html")).toHaveCSS("--motion", "0ms");
  });
});
