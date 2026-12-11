import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  commentOverHttp,
  likeOverHttp,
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

const feedCard = (page: Page, marker: string) =>
  page
    .getByRole("list", { name: "Khoảnh khắc" })
    .getByRole("article")
    .filter({ hasText: marker });

const likeName = (count: number) =>
  new RegExp(`^Thích khoảnh khắc của .+, ${count} lượt thích$`);

test.describe("Account suspension and moments across the real boundaries (FEAT-012-T06.4)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("an administrator hides and restores a member's moment and interactions", async () => {
    const run = randomUUID().slice(0, 8);
    const [admin, lan, minh, saigon, viewer] = await Promise.all([
      seedAccount(`An Admin ${run}`, "admin"),
      seedAccount(`Lan Author ${run}`),
      seedAccount(`Minh Subject ${run}`),
      seedAccount(`Saigon Bites ${run}`, "business"),
      seedAccount(`Hoa Viewer ${run}`),
    ]);
    const [adminToken, lanToken, minhToken, saigonToken, viewerToken] =
      await Promise.all(
        [admin, lan, minh, saigon, viewer].map((account) =>
          apiAccessToken(account),
        ),
      );

    // Lan's moment is the one other authors interact with and the feed's
    // proof that the page loaded; Minh's is the moment that gets hidden.
    const lanMarker = `Lan ở Hội An ${run}`;
    const minhMarker = `Minh ở Đà Lạt ${run}`;
    const lanPost = await publishMomentOverHttp(lanToken, lanMarker);
    const minhPost = await publishMomentOverHttp(minhToken, minhMarker);
    const minhComment = `Minh nói: đẹp quá ${run}`;
    const saigonComment = `Saigon Bites nói: ghé quán ${run}`;
    const lanComment = `Lan nói: cảm ơn ${run}`;

    // Minh's moment has two likes and one comment, from others.
    await likeOverHttp(lanToken, minhPost.postId);
    await likeOverHttp(saigonToken, minhPost.postId);
    await commentOverHttp(lanToken, minhPost.postId, lanComment);
    // Lan's moment has likes and comments from Minh and Saigon Bites.
    await likeOverHttp(minhToken, lanPost.postId);
    await likeOverHttp(saigonToken, lanPost.postId);
    await commentOverHttp(minhToken, lanPost.postId, minhComment);
    await commentOverHttp(saigonToken, lanPost.postId, saigonComment);

    const { page } = await sessions.open(viewer);

    const setStatus = async (action: "suspension" | "reactivation") => {
      const res = await momentsApi<{ status: string }>(
        adminToken,
        "POST",
        `/admin/accounts/${minh.accountId}/${action}`,
        {
          body:
            action === "suspension"
              ? { reason: "Repeated spam reports verified by moderation" }
              : { reason: "Appeal reviewed and approved" },
        },
      );
      expect(res.status).toBe(200);
      expect(res.body.status).toBe(
        action === "suspension" ? "suspended" : "active",
      );
    };
    const readPost = async (postId: string) =>
      momentsApi<MomentPost>(viewerToken, "GET", `/posts/${postId}`);
    const readComments = async (postId: string) => {
      const res = await momentsApi<{ items: MomentComment[] }>(
        viewerToken,
        "GET",
        `/posts/${postId}/comments`,
      );
      expect(res.status).toBe(200);
      return res.body.items.map(({ text }) => text);
    };

    await test.step("T06.4-AC-01: suspending the author hides the moment, reactivating restores it", async () => {
      await page.goto("/moments");
      await expect(feedCard(page, minhMarker)).toBeVisible();
      await expect(
        feedCard(page, minhMarker).getByRole("button", { name: likeName(2) }),
      ).toBeVisible();

      await setStatus("suspension");

      await page.reload();
      // Wait for the feed to load before asserting that a moment is absent.
      await expect(feedCard(page, lanMarker)).toBeVisible();
      await expect(feedCard(page, minhMarker)).toHaveCount(0);
      await page.goto(`/moments/${minhPost.postId}`);
      await expect(
        page.getByRole("heading", {
          level: 1,
          name: "Không tìm thấy khoảnh khắc",
        }),
      ).toBeVisible();
      const hidden = await readPost(minhPost.postId);
      expect(hidden.status).toBe(404);
      expect(hidden.headers.get("Content-Type")).toContain(
        "application/problem+json",
      );
      expect(hidden.body).toMatchObject({
        type: "urn:tripmind:problem:post-not-found",
      });

      await setStatus("reactivation");

      await page.goto("/moments");
      const card = feedCard(page, minhMarker);
      await expect(card).toBeVisible();
      await expect(
        card.getByRole("button", { name: likeName(2) }),
      ).toBeVisible();
      await expect(
        card.getByRole("link", { name: /, 1 bình luận$/ }),
      ).toBeVisible();
      await page.goto(`/moments/${minhPost.postId}`);
      await expect(
        page.getByRole("heading", { level: 1, name: minh.displayName }),
      ).toBeVisible();
      await expect(page.getByText(lanComment)).toBeVisible();
      const restored = await readPost(minhPost.postId);
      expect(restored.status).toBe(200);
      expect(restored.body).toMatchObject({ likeCount: 2, commentCount: 1 });
    });

    await test.step("T06.4-AC-02: suspending an account hides its likes and comments on another author's moment", async () => {
      await page.goto("/moments");
      await expect(
        feedCard(page, lanMarker).getByRole("button", { name: likeName(2) }),
      ).toBeVisible();

      await setStatus("suspension");

      await page.reload();
      const card = feedCard(page, lanMarker);
      await expect(card).toBeVisible();
      await expect(
        card.getByRole("button", { name: likeName(1) }),
      ).toBeVisible();
      await expect(
        card.getByRole("link", { name: /, 1 bình luận$/ }),
      ).toBeVisible();
      await page.goto(`/moments/${lanPost.postId}`);
      const rows = page
        .getByRole("region", { name: "Bình luận" })
        .getByRole("article");
      await expect(rows).toHaveCount(1);
      await expect(rows.first()).toContainText(saigonComment);
      await expect(page.getByText(minhComment)).toHaveCount(0);
      await expect(
        page.getByRole("button", { name: "Đến phần bình luận, 1 bình luận" }),
      ).toBeVisible();
      expect((await readPost(lanPost.postId)).body).toMatchObject({
        likeCount: 1,
        commentCount: 1,
      });
      expect(await readComments(lanPost.postId)).toEqual([saigonComment]);

      await setStatus("reactivation");

      await page.goto(`/moments/${lanPost.postId}`);
      await expect(rows).toHaveCount(2);
      await expect(rows.nth(0)).toContainText(minhComment);
      await expect(rows.nth(1)).toContainText(saigonComment);
      await expect(
        page.getByRole("button", { name: "Đến phần bình luận, 2 bình luận" }),
      ).toBeVisible();
      await page.goto("/moments");
      await expect(
        feedCard(page, lanMarker).getByRole("button", { name: likeName(2) }),
      ).toBeVisible();
      expect((await readPost(lanPost.postId)).body).toMatchObject({
        likeCount: 2,
        commentCount: 2,
      });
      expect(await readComments(lanPost.postId)).toEqual([
        minhComment,
        saigonComment,
      ]);
    });
  });
});
