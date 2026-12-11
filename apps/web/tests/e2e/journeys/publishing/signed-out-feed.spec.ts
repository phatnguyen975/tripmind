import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import {
  momentsApi,
  publishMomentOverHttp,
  type MomentComment,
  type MomentPost,
} from "../support/moments.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

test.describe("Signed-out moments across the real boundaries (FEAT-012-T06.3)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("a signed-out visitor reads the feed and is offered sign-in on like", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Lan Author ${run}`);
    const reader = await seedAccount(`Minh Reader ${run}`);
    const authorToken = await apiAccessToken(author);
    const readerToken = await apiAccessToken(reader);
    const marker = `Cà phê sữa đá ${run}`;
    const commentText = `Nhớ quá ${run}`;
    const post = await publishMomentOverHttp(authorToken, marker);
    const postId = post.postId;
    expect(
      (await momentsApi(readerToken, "PUT", `/posts/${postId}/my-like`)).status,
    ).toBe(200);
    expect(
      (
        await momentsApi(readerToken, "POST", `/posts/${postId}/comments`, {
          body: { text: commentText },
          idempotencyKey: randomUUID(),
        })
      ).status,
    ).toBe(201);

    // A fresh context carries no session and no stored state.
    const { page } = await sessions.openSignedOut();
    const card = page
      .getByRole("list", { name: "Khoảnh khắc" })
      .getByRole("article")
      .filter({ hasText: marker });
    const likeButton = card.getByRole("button", {
      name: /^Thích khoảnh khắc của .+, \d+ lượt thích$/,
    });

    await test.step("T06.3-AC-01: read the feed without a session, with no viewer state", async () => {
      const feedResponse = page.waitForResponse(
        (res) =>
          res.request().method() === "GET" &&
          new URL(res.url()).pathname === "/posts",
      );
      await page.goto("/moments");
      const feed = await feedResponse;
      expect(feed.status()).toBe(200);
      expect(feed.request().headers().authorization).toBeUndefined();
      const raw = await feed.text();
      const items = (JSON.parse(raw) as { items: MomentPost[] }).items;
      const served = items.find(({ postId: id }) => id === postId);
      expect(served).toMatchObject({
        likeCount: 1,
        commentCount: 1,
        author: { displayName: author.displayName },
        viewer: null,
      });
      // No post, whoever wrote it, says what the visitor may do.
      expect(items.every(({ viewer }) => viewer === null)).toBe(true);
      expect(raw).not.toMatch(/likedByMe|canEdit|canWithdraw/);

      await expect(card).toBeVisible();
      await expect(
        card.getByRole("heading", { level: 2, name: author.displayName }),
      ).toBeVisible();
      await expect(likeButton).toHaveAttribute("aria-pressed", "false");
      await expect(likeButton).toHaveAccessibleName(/, 1 lượt thích$/);
      await expect(
        card.getByRole("link", {
          name: `Bình luận về khoảnh khắc của ${author.displayName}, 1 bình luận`,
        }),
      ).toBeVisible();
      // A signed-out visitor sees no author actions.
      await expect(
        card.getByRole("button", { name: "Thao tác khoảnh khắc" }),
      ).toHaveCount(0);

      // The moment's comments are public as well.
      const commentsResponse = page.waitForResponse(
        (res) =>
          res.request().method() === "GET" &&
          new URL(res.url()).pathname === `/posts/${postId}/comments`,
      );
      await card.getByRole("link", { name: /^Bình luận về/ }).click();
      const comments = await commentsResponse;
      expect(comments.request().headers().authorization).toBeUndefined();
      const rawComments = await comments.text();
      const listed = (JSON.parse(rawComments) as { items: MomentComment[] })
        .items;
      expect(listed.map(({ text }) => text)).toEqual([commentText]);
      expect(listed.every(({ viewer }) => viewer === null)).toBe(true);
      expect(rawComments).not.toMatch(/canDelete/);
      const rows = page
        .getByRole("region", { name: "Bình luận" })
        .getByRole("article");
      await expect(rows).toHaveCount(1);
      await expect(rows.first()).toContainText(reader.displayName);
      await expect(rows.first()).toContainText(commentText);
      await expect(
        page.getByRole("button", { name: "Xóa", exact: false }),
      ).toHaveCount(0);

      await page.goto("/moments");
      await expect(card).toBeVisible();
    });

    await test.step("T06.3-AC-02: like asks the visitor to sign in, and dismissing keeps the feed usable", async () => {
      const writes: string[] = [];
      page.on("request", (req) => {
        if (req.method() !== "GET" && req.url().includes("/posts/")) {
          writes.push(`${req.method()} ${new URL(req.url()).pathname}`);
        }
      });

      await likeButton.click();
      const dialog = page.getByRole("dialog", {
        name: "Đăng nhập để tiếp tục",
      });
      await expect(dialog).toBeVisible();
      await expect(
        dialog.getByRole("button", { name: "Đăng nhập" }),
      ).toBeVisible();

      await dialog.getByRole("button", { name: "Để sau" }).click();
      await expect(dialog).toBeHidden();
      await expect(likeButton).toBeFocused();
      // Nothing was liked, on the page or in storage.
      await expect(likeButton).toHaveAttribute("aria-pressed", "false");
      await expect(likeButton).toHaveAccessibleName(/, 1 lượt thích$/);
      expect(writes).toEqual([]);
      expect(
        (await momentsApi<MomentPost>(null, "GET", `/posts/${postId}`)).body,
      ).toMatchObject({ likeCount: 1, viewer: null });
      expect(
        (await momentsApi<MomentPost>(readerToken, "GET", `/posts/${postId}`))
          .body.likeCount,
      ).toBe(1);

      // The feed still works: the card stays, and reading goes on.
      await expect(card).toBeVisible();
      await card.getByRole("link", { name: /^Bình luận về/ }).click();
      await expect(page).toHaveURL(new RegExp(`/moments/${postId}$`));
      await expect(
        page.getByRole("heading", { level: 1, name: author.displayName }),
      ).toBeVisible();
      expect(writes).toEqual([]);
    });
  });
});
