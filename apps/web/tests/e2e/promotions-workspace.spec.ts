import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const API = "http://127.0.0.1:8080";
const POST_ID = "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c";

const samplePromotion = {
  postId: POST_ID,
  revision: 1,
  state: "rejected",
  content: {
    type: "doc",
    content: [
      {
        type: "paragraph",
        content: [{ type: "text", text: "Weekend 20% off in District 1" }],
      },
    ],
  },
  images: [],
  createdAt: "2026-12-13T07:00:00Z",
  submittedAt: "2026-12-13T07:00:00Z",
  publishedAt: null,
  latestDecision: {
    id: "8b1d2e3f-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
    revision: 1,
    decision: "reject",
    recordedAt: "2026-12-13T08:00:00Z",
    reason: "Missing opening hours detail",
  },
  moderationHistory: [
    {
      id: "8b1d2e3f-4a5b-4c6d-8e9f-0a1b2c3d4e5f",
      revision: 1,
      decision: "reject",
      recordedAt: "2026-12-13T08:00:00Z",
      reason: "Missing opening hours detail",
    },
  ],
};

test.describe("Business promotional workspace", () => {
  test("passes WCAG 2.2 AA and has zero horizontal overflow on /promotions and /promotions/:postId", async ({
    page,
  }) => {
    await page.route(`${API}/auth/refresh`, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          accessToken: "mock-business-token",
          account: {
            id: "11111111-1111-4111-8111-111111111111",
            role: "business",
            displayName: "Saigon Bites",
            avatarUrl: null,
          },
        }),
      }),
    );

    await page.route(`${API}/promotions?*`, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ items: [samplePromotion], nextCursor: null }),
      }),
    );

    await page.route(`${API}/promotions/${POST_ID}`, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(samplePromotion),
      }),
    );

    for (const width of [320, 390, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      await page.goto("/promotions");
      await expect(
        page.getByText("Weekend 20% off in District 1"),
      ).toBeVisible();
      const overflow = await page.evaluate(
        () =>
          document.documentElement.scrollWidth >
          document.documentElement.clientWidth,
      );
      expect(overflow).toBe(false);
    }

    const listResults = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(listResults.violations).toEqual([]);

    await page.goto(`/promotions/${POST_ID}`);
    await expect(page.getByText("Missing opening hours detail")).toBeVisible();

    const detailResults = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(detailResults.violations).toEqual([]);
  });
});
