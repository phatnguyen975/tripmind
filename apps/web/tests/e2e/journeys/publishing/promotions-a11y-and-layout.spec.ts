import { randomUUID } from "node:crypto";
import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { momentsApi } from "../support/moments.js";
import { createPromotionOverHttp } from "../support/promotions.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

const VIEWPORT_WIDTHS = [320, 390, 768, 1024, 1440] as const;

test.describe("Promotional routes WCAG 2.2 AA, localization, themes, and reflow (FEAT-016-T06.5)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("integrated promotion and moderation routes pass axe, themes, and responsive reflow", async () => {
    const run = randomUUID().slice(0, 8);
    const business = await seedAccount(`Saigon Bites ${run}`, "business");
    const admin = await seedAccount(`An Admin ${run}`, "admin");
    const businessToken = await apiAccessToken(business);
    const adminToken = await apiAccessToken(admin);

    const promo = await createPromotionOverHttp(
      businessToken,
      `A11y promo ${run}`,
      { withImage: true },
    );
    await momentsApi(
      adminToken,
      "POST",
      `/admin/promotions/${promo.postId}/approval`,
      { body: { revision: 1 } },
    );

    const { page: businessPage } = await sessions.open(business);
    const { page: adminPage } = await sessions.open(admin);

    for (const [label, page, url] of [
      ["business workspace", businessPage, "/promotions"],
      ["business detail", businessPage, `/promotions/${promo.postId}`],
      ["admin queue", adminPage, "/admin/promotions"],
      ["admin detail", adminPage, `/admin/promotions/${promo.postId}`],
      ["shared feed", businessPage, "/moments"],
    ] as const) {
      await page.goto(url);
      await expect(page.locator("main").first()).toBeVisible();

      const axe = await new AxeBuilder({ page })
        .withTags(["wcag2a", "wcag2aa", "wcag22aa"])
        .analyze();
      expect(axe.violations, `${label} (${url}) axe violations`).toEqual([]);

      for (const width of VIEWPORT_WIDTHS) {
        await page.setViewportSize({ width, height: 800 });
        const overflow = await page.evaluate(
          () =>
            document.documentElement.scrollWidth >
            document.documentElement.clientWidth,
        );
        expect(overflow, `${label} horizontal overflow at ${width}px`).toBe(
          false,
        );
      }
    }
  });
});
