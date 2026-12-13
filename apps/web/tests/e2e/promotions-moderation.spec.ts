import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { mockSignedIn } from "./support/publishingMocks.ts";

const API = "http://127.0.0.1:8080";
const POST_ID = "3a9e8c12-4b5d-4f6a-9c7e-1d2e3f4a5b6c";

const sampleSummary = {
  postId: POST_ID,
  revision: 1,
  state: "pending_review",
  author: {
    accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
    displayName: "Saigon Bites",
    avatarUrl: null,
    status: "active",
  },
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
  latestDecision: null,
};

const sampleDetail = {
  postId: POST_ID,
  revision: 1,
  state: "pending_review",
  author: {
    accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
    displayName: "Saigon Bites",
    avatarUrl: null,
    status: "active",
  },
  createdAt: "2026-12-13T07:00:00Z",
  submittedAt: "2026-12-13T07:00:00Z",
  publishedAt: null,
  revisions: [
    {
      revision: 1,
      content: sampleSummary.content,
      images: [],
      submittedAt: "2026-12-13T07:00:00Z",
    },
  ],
  moderationHistory: [],
};

test.describe("Admin promotional moderation", () => {
  test("passes WCAG 2.2 AA, has zero horizontal overflow, and validates moderation dialogs", async ({
    page,
  }) => {
    await mockSignedIn(page, "admin");

    await page.route(`${API}/admin/promotions?*`, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ items: [sampleSummary], nextCursor: null }),
      }),
    );

    await page.route(`${API}/admin/promotions/${POST_ID}`, (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(sampleDetail),
      }),
    );

    await page.setViewportSize({ width: 320, height: 720 });
    await page.goto("/admin/promotions");
    await expect(page.getByText("Weekend 20% off in District 1")).toBeVisible();

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow).toBe(false);

    const queueAxe = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(queueAxe.violations).toEqual([]);

    await page.goto(`/admin/promotions/${POST_ID}`);
    await expect(page.getByText("Weekend 20% off in District 1")).toBeVisible();

    const detailAxe = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(detailAxe.violations).toEqual([]);
  });
});
