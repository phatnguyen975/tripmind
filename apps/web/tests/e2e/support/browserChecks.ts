import AxeBuilder from "@axe-core/playwright";
import { expect, type Page } from "@playwright/test";

export type Locale = "vi" | "en";
export type Theme = "light" | "dark";

export async function setPreferences(page: Page, locale: Locale, theme: Theme) {
  await page.addInitScript(
    ([nextLocale, nextTheme]) => {
      window.localStorage.setItem("tripmind-locale", nextLocale);
      window.localStorage.setItem("tripmind-theme", nextTheme);
    },
    [locale, theme],
  );
}

export async function expectNoOverflow(page: Page) {
  const overflow = await page.evaluate(
    () =>
      document.documentElement.scrollWidth >
      document.documentElement.clientWidth,
  );
  expect(overflow).toBe(false);
}

/**
 * An open modal is fixed and scrolls by itself, so it never widens the document
 * that `expectNoOverflow` measures. This checks the dialog's own box, when one
 * is open.
 */
export async function expectNoDialogOverflow(page: Page) {
  const dialog = page.getByRole("dialog");
  if ((await dialog.count()) === 0) return;
  const overflow = await dialog.evaluate((node) => {
    const box = node.getBoundingClientRect();
    return {
      title: node.querySelector("h2")?.textContent,
      scrollsSideways: node.scrollWidth > node.clientWidth,
      outsideViewport: box.left < 0 || box.right > window.innerWidth,
    };
  });
  expect(overflow, `dialog "${overflow.title}"`).toMatchObject({
    scrollsSideways: false,
    outsideViewport: false,
  });
}

export async function expectNoSeriousViolations(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(
    results.violations
      .filter(
        (violation) =>
          violation.impact === "critical" || violation.impact === "serious",
      )
      .map((violation) => ({
        id: violation.id,
        nodes: violation.nodes.map((node) => node.target),
      })),
  ).toEqual([]);
}

/** Every axe violation of any impact, for pages that must have none. */
export async function expectNoViolations(page: Page) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(
    results.violations.map((violation) => ({
      id: violation.id,
      impact: violation.impact,
      nodes: violation.nodes.map((node) => node.target),
    })),
  ).toEqual([]);
}
