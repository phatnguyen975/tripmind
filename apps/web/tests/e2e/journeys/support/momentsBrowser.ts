import { expect, type Locator, type Page } from "@playwright/test";

/**
 * The WCAG contrast ratio of a control's text against its own background.
 * axe leaves a one-digit count unchecked as too short to judge, so counts
 * are measured here.
 */
export async function contrastOf(control: Locator): Promise<number> {
  const [text, background] = await control.evaluate((element) => {
    const style = getComputedStyle(element);
    return [style.color, style.backgroundColor];
  });
  const luminance = (color: string) => {
    const [r, g, b] = color
      .match(/\d+(\.\d+)?/g)!
      .slice(0, 3)
      .map(Number);
    const channel = (value: number) => {
      const c = value / 255;
      return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * channel(r!) + 0.7152 * channel(g!) + 0.0722 * channel(b!);
  };
  const [lighter, darker] = [luminance(text), luminance(background)].sort(
    (a, b) => b - a,
  );
  return (lighter! + 0.05) / (darker! + 0.05);
}

/** Moves focus with Tab until `target` has it, as a keyboard user would. */
export async function tabTo(page: Page, target: Locator): Promise<void> {
  for (let press = 0; press < 40; press += 1) {
    await page.keyboard.press("Tab");
    if (
      await target.evaluate((element) => element === document.activeElement)
    ) {
      return;
    }
  }
  throw new Error("Tab never reached the target.");
}

/** Expects the control's box to be at least 44 by 44 CSS px. */
export async function expectTargetSize(control: Locator): Promise<void> {
  await expect(control).toBeVisible();
  const box = await control.boundingBox();
  expect(box, "the control has a box").not.toBeNull();
  expect(box!.width).toBeGreaterThanOrEqual(44);
  expect(box!.height).toBeGreaterThanOrEqual(44);
}

/** The text of the polite live region of the Moments pages. */
export function announcer(page: Page): Locator {
  return page.getByTestId("moments-announcer");
}
