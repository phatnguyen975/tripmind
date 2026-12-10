import { expect, test } from "@playwright/test";
import { post } from "../support/publishingFixtures.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.ts";
import { mockPost, mockSignedIn } from "./support/publishingMocks.ts";

for (const locale of ["vi", "en"] as const) {
  for (const theme of ["light", "dark"] as const) {
    test(`shows readable comments at 320px in ${locale} and ${theme}`, async ({
      page,
    }) => {
      await page.setViewportSize({ width: 320, height: 800 });
      await setPreferences(page, locale, theme);
      await mockSignedIn(page);
      const moment = post();
      await mockPost(page, moment);
      const text = "<b>Plain text</b>\n" + "x".repeat(180);
      await page.route("**/posts/*/comments?*", (route) =>
        route.fulfill({
          json: {
            items: [
              {
                commentId: "8e0a2c4e-6a8c-4e0a-b2c4-5d7f9b1d3f46",
                text,
                author: { displayName: "Minh", avatarUrl: null },
                createdAt: "2026-12-09T03:30:00Z",
                viewer: { canDelete: true },
              },
            ],
            nextCursor: null,
          },
        }),
      );
      await page.goto(`/moments/${moment.postId}`);
      const comments = page.getByRole("region", {
        name: locale === "vi" ? "Bình luận" : "Comments",
      });
      await expect(comments.getByText(/<b>Plain text<\/b>/)).toBeVisible();
      await expect(comments.locator("b")).toHaveCount(0);
      await expectNoOverflow(page);
      await expectNoSeriousViolations(page);
      const trigger = comments.getByRole("button", {
        name: locale === "vi" ? "Xóa bình luận của bạn" : "Delete your comment",
      });
      await trigger.focus();
      await page.keyboard.press("Enter");
      await expect(page.getByRole("dialog")).toBeVisible();
      await expectNoSeriousViolations(page);
      await page.keyboard.press("Escape");
      await expect(trigger).toBeFocused();
    });
  }
}
