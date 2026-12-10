import { expect, test } from "@playwright/test";
import { post } from "../support/publishingFixtures.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.ts";
import { mockPost, mockSignedIn } from "./support/publishingMocks.ts";

test("replays a lost response and deletes the accepted comment", async ({
  page,
}) => {
  await setPreferences(page, "en", "light");
  await mockSignedIn(page);
  const moment = post();
  const comment = {
    commentId: "8e0a2c4e-6a8c-4e0a-b2c4-5d7f9b1d3f46",
    text: "A comment from Chromium",
    author: { displayName: "Minh", avatarUrl: null },
    createdAt: "2026-12-09T03:30:00Z",
    viewer: { canDelete: true },
  };
  let count = 0;
  let key: string | undefined;
  await page.route("**/posts/*", (route) =>
    route.fulfill({ json: { ...moment, commentCount: count } }),
  );
  await page.route("**/posts/*/comments?*", (route) =>
    route.fulfill({
      json: { items: count ? [comment] : [], nextCursor: null },
    }),
  );
  await page.route("**/posts/*/comments", (route) => {
    const next = route.request().headers()["idempotency-key"];
    expect(next).toBeTruthy();
    if (key) {
      expect(next).toBe(key);
      return route.fulfill({ json: comment });
    }
    key = next;
    count = 1;
    return route.abort();
  });
  await page.route(`**/posts/*/comments/${comment.commentId}`, (route) => {
    expect(route.request().method()).toBe("DELETE");
    count = 0;
    return route.fulfill({ status: 204 });
  });
  await page.goto(`/moments/${moment.postId}`);
  await expect(page.getByText("No comments yet.")).toBeVisible();
  const field = page.getByRole("textbox", { name: "Write a comment" });
  await field.fill(comment.text);
  await page.getByRole("button", { name: "Send", exact: true }).click();
  await expect(page.getByRole("button", { name: "Try again" })).toBeFocused();
  await expectNoSeriousViolations(page);
  await page.keyboard.press("Enter");
  await expect(page.getByText(comment.text, { exact: true })).toHaveCount(1);
  await expect(field).toBeFocused();
  await expect(
    page.getByRole("button", { name: "Go to comments, 1 comment" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Delete your comment" }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Delete", exact: true })
    .click();
  await expect(page.getByText(comment.text, { exact: true })).toHaveCount(0);
  await expect(
    page.getByRole("button", { name: "Go to comments, 0 comments" }),
  ).toBeVisible();
});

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
