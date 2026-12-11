import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  momentsApi,
  publishMomentOverHttp,
  type MomentPost,
} from "../support/moments.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

const feedOf = (page: Page) =>
  page.getByRole("list", { name: "Khoảnh khắc" }).getByRole("article");

/**
 * The position of each marker among the feed's cards, once every marker is
 * shown, or -1 when absent.
 */
async function feedPositions(page: Page, markers: string[]) {
  for (const marker of markers) {
    await expect(feedOf(page).filter({ hasText: marker })).toBeVisible();
  }
  const texts = await feedOf(page).allInnerTexts();
  return markers.map((marker) =>
    texts.findIndex((text) => text.includes(marker)),
  );
}

test.describe("Moment authoring across the real boundaries (FEAT-012-T06.1)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("a member publishes, edits and withdraws a moment", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Mai Author ${run}`);
    const reader = await seedAccount(`Hoa Reader ${run}`);
    const { page } = await sessions.open(author);
    const authorToken = await apiAccessToken(author);
    const readerToken = await apiAccessToken(reader);
    const marker = `Sáng Sài Gòn ${run}`;
    const newerMarker = `Chiều Thủ Thiêm ${run}`;
    let published!: MomentPost;

    await test.step("T06.1-AC-01: publish rich text and read it back after a reload", async () => {
      await page.goto("/moments");
      await page.getByRole("button", { name: "Chia sẻ khoảnh khắc…" }).click();
      const editor = page.getByRole("textbox", {
        name: "Nội dung khoảnh khắc",
      });
      await expect(editor).toBeFocused();
      const toolbar = page.getByRole("toolbar", { name: "Định dạng" });
      // Toolbar commands return focus to the editor before typing goes on.
      const format = async (name: string) => {
        await toolbar.getByRole("button", { name, exact: true }).click();
        await expect(editor).toBeFocused();
      };

      await format("Tiêu đề");
      await page.keyboard.type(marker);
      await page.keyboard.press("Enter");
      await page.keyboard.type("Một ly ");
      await format("Đậm");
      await page.keyboard.type("cà phê sữa đá");
      await format("Đậm");
      await page.keyboard.type(" bên hồ.");
      await page.keyboard.press("Enter");
      await format("Danh sách dấu chấm");
      await page.keyboard.type("Chợ Bến Thành");
      await page.keyboard.press("Enter");
      await page.keyboard.type("Phố đi bộ Nguyễn Huệ");
      await page.keyboard.press("Enter");
      await page.keyboard.press("Enter");
      await page.keyboard.type("Bản đồ");
      for (let step = 0; step < "Bản đồ".length; step += 1) {
        await page.keyboard.press("Shift+ArrowLeft");
      }
      await toolbar.getByRole("button", { name: "Liên kết" }).click();
      await page
        .getByRole("textbox", { name: "Địa chỉ liên kết" })
        .fill("https://example.test/ban-do");
      await page.getByRole("button", { name: "Áp dụng" }).click();

      const startedAt = Date.now();
      const response = page.waitForResponse(
        (res) =>
          res.request().method() === "POST" &&
          new URL(res.url()).pathname === "/moments",
      );
      await page.getByRole("button", { name: "Đăng", exact: true }).click();
      const created = await response;
      expect(created.status()).toBe(201);
      published = (await created.json()) as MomentPost;
      const finishedAt = Date.now();

      expect(published).toMatchObject({
        kind: "moment",
        author: { displayName: author.displayName },
        revision: 1,
        editedAt: null,
        likeCount: 0,
        commentCount: 0,
        viewer: { canEdit: true, canWithdraw: true },
      });
      const publishedAt = Date.parse(published.publishedAt);
      expect(publishedAt).toBeGreaterThanOrEqual(startedAt - 5_000);
      expect(publishedAt).toBeLessThanOrEqual(finishedAt + 5_000);

      // Placed at the top of the feed without a reload.
      await expect(page.getByText("Đã đăng khoảnh khắc.")).toBeAttached();
      await expect(feedOf(page).first()).toContainText(marker);

      await page.reload();
      await expect(feedOf(page).first()).toContainText(marker);
      const card = feedOf(page).filter({ hasText: marker });
      await expect(
        card.getByRole("heading", { level: 2, name: author.displayName }),
      ).toBeVisible();
      await expect(card.locator("time")).toHaveAttribute(
        "datetime",
        published.publishedAt,
      );
      await expect(card.locator("time")).not.toBeEmpty();
      await expect(card.getByText("Đã sửa", { exact: false })).toHaveCount(0);
      await expect(
        card.getByRole("heading", { level: 3, name: marker }),
      ).toBeVisible();
      await expect(card.locator("strong")).toHaveText("cà phê sữa đá");
      await expect(card.getByRole("listitem")).toHaveText([
        "Chợ Bến Thành",
        "Phố đi bộ Nguyễn Huệ",
      ]);
      const link = card.getByRole("link", { name: "Bản đồ" });
      await expect(link).toHaveAttribute("href", "https://example.test/ban-do");
      await expect(link).toHaveAttribute(
        "rel",
        /noopener noreferrer nofollow ugc/,
      );
    });

    await test.step("T06.1-AC-02: edit the current revision while identity, time, position and interactions stay", async () => {
      // Another member likes and comments, then publishes a newer moment, so
      // the edited moment sits below it with interactions of its own.
      const liked = await momentsApi(
        readerToken,
        "PUT",
        `/posts/${published.postId}/my-like`,
      );
      expect(liked.status).toBe(200);
      const commented = await momentsApi(
        readerToken,
        "POST",
        `/posts/${published.postId}/comments`,
        { body: { text: "Đẹp quá!" }, idempotencyKey: randomUUID() },
      );
      expect(commented.status).toBe(201);
      await publishMomentOverHttp(readerToken, newerMarker);

      await page.reload();
      const [newerBefore, editedBefore] = await feedPositions(page, [
        newerMarker,
        marker,
      ]);
      expect(newerBefore).toBeGreaterThanOrEqual(0);
      expect(editedBefore).toBe(newerBefore + 1);
      const card = feedOf(page).filter({ hasText: marker });
      const likeButton = card.getByRole("button", {
        name: `Thích khoảnh khắc của ${author.displayName}, 1 lượt thích`,
      });
      const commentLink = card.getByRole("link", {
        name: `Bình luận về khoảnh khắc của ${author.displayName}, 1 bình luận`,
      });
      await expect(likeButton).toBeVisible();
      await expect(commentLink).toBeVisible();

      await card.getByRole("button", { name: "Thao tác khoảnh khắc" }).click();
      await page.getByRole("menuitem", { name: "Sửa" }).click();
      const editor = card.getByRole("textbox", {
        name: "Nội dung khoảnh khắc",
      });
      await expect(editor).toBeFocused();
      await page.keyboard.press("ControlOrMeta+End");
      await page.keyboard.press("Enter");
      const addition = `Cập nhật buổi tối ${run}`;
      await page.keyboard.type(addition);

      const request = page.waitForRequest(
        (req) =>
          req.method() === "PUT" &&
          new URL(req.url()).pathname === `/moments/${published.postId}`,
      );
      const response = page.waitForResponse(
        (res) =>
          res.request().method() === "PUT" &&
          new URL(res.url()).pathname === `/moments/${published.postId}`,
      );
      await card.getByRole("button", { name: "Lưu" }).click();
      expect((await request).postDataJSON()).toMatchObject({ revision: 1 });
      const saved = await response;
      expect(saved.status()).toBe(200);
      const edited = (await saved.json()) as MomentPost;
      expect(edited).toMatchObject({
        postId: published.postId,
        revision: 2,
        publishedAt: published.publishedAt,
        likeCount: 1,
        commentCount: 1,
      });
      expect(edited.editedAt).not.toBeNull();
      await expect(page.getByText("Đã lưu thay đổi.")).toBeAttached();

      await page.reload();
      const [newerAfter, editedAfter] = await feedPositions(page, [
        newerMarker,
        marker,
      ]);
      expect(editedAfter).toBe(newerAfter + 1);
      await expect(card).toContainText(addition);
      await expect(card.locator("time")).toHaveAttribute(
        "datetime",
        published.publishedAt,
      );
      await expect(card.getByText("Đã sửa", { exact: false })).toBeVisible();
      await expect(likeButton).toBeVisible();
      await expect(commentLink).toBeVisible();
      await expect(commentLink).toHaveAttribute(
        "href",
        `/moments/${published.postId}`,
      );

      const read = await momentsApi<MomentPost>(
        authorToken,
        "GET",
        `/posts/${published.postId}`,
      );
      expect(read.status).toBe(200);
      expect(read.body).toMatchObject({
        postId: published.postId,
        revision: 2,
        publishedAt: published.publishedAt,
        editedAt: edited.editedAt,
        likeCount: 1,
        commentCount: 1,
      });
      expect(JSON.stringify(read.body.content)).toContain(addition);

      // The reader's own like and comment survive the edit, not only the totals.
      const readerView = await momentsApi<MomentPost>(
        readerToken,
        "GET",
        `/posts/${published.postId}`,
      );
      expect(readerView.body.viewer).toMatchObject({ likedByMe: true });
      const comments = await momentsApi<{ items: Array<{ text: string }> }>(
        readerToken,
        "GET",
        `/posts/${published.postId}/comments`,
      );
      expect(comments.status).toBe(200);
      expect(comments.body.items.map(({ text }) => text)).toEqual(["Đẹp quá!"]);
    });

    await test.step("T06.1-AC-03: withdraw, then the moment is gone from the feed and its link", async () => {
      await page.reload();
      const card = feedOf(page).filter({ hasText: marker });
      await card.getByRole("button", { name: "Thao tác khoảnh khắc" }).click();
      await page.getByRole("menuitem", { name: "Gỡ khoảnh khắc" }).click();
      const dialog = page.getByRole("dialog", { name: "Gỡ khoảnh khắc này?" });
      await expect(dialog).toBeVisible();
      const response = page.waitForResponse(
        (res) =>
          res.request().method() === "DELETE" &&
          new URL(res.url()).pathname === `/moments/${published.postId}`,
      );
      await dialog.getByRole("button", { name: "Gỡ khoảnh khắc" }).click();
      expect((await response).status()).toBe(204);
      await expect(dialog).toBeHidden();
      await expect(page.getByText("Đã gỡ khoảnh khắc.")).toBeAttached();
      await expect(card).toHaveCount(0);

      await page.reload();
      await expect(feedOf(page).filter({ hasText: newerMarker })).toBeVisible();
      await expect(card).toHaveCount(0);

      await page.goto(`/moments/${published.postId}`);
      await expect(
        page.getByRole("heading", {
          level: 1,
          name: "Không tìm thấy khoảnh khắc",
        }),
      ).toBeVisible();
      await expect(page.getByText(marker)).toHaveCount(0);

      for (const token of [authorToken, readerToken, null]) {
        const read = await momentsApi<{ type: string; status: number }>(
          token,
          "GET",
          `/posts/${published.postId}`,
        );
        expect(read.status).toBe(404);
        expect(read.headers.get("Content-Type")).toContain(
          "application/problem+json",
        );
        expect(read.body).toMatchObject({
          type: "urn:tripmind:problem:post-not-found",
          status: 404,
        });
      }
    });
  });
});
