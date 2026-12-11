import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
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

const likeName = /^Thích khoảnh khắc của .+, \d+ lượt thích$/;

const feedCard = (page: Page, marker: string) =>
  page
    .getByRole("list", { name: "Khoảnh khắc" })
    .getByRole("article")
    .filter({ hasText: marker });

const commentsOf = (page: Page) =>
  page.getByRole("region", { name: "Bình luận" }).getByRole("article");

async function toggleLike(page: Page, marker: string, method: string) {
  const response = page.waitForResponse(
    (res) =>
      res.request().method() === method &&
      new URL(res.url()).pathname.endsWith("/my-like"),
  );
  await feedCard(page, marker).getByRole("button", { name: likeName }).click();
  expect((await response).status()).toBe(200);
}

/** Expects the like button's pressed state and the count it announces. */
async function expectLike(
  page: Page,
  marker: string,
  pressed: boolean,
  count: number,
) {
  const button = feedCard(page, marker).getByRole("button", {
    name: likeName,
  });
  await expect(button).toHaveAttribute("aria-pressed", String(pressed));
  await expect(button).toHaveAccessibleName(
    new RegExp(`, ${count} lượt thích$`),
  );
}

test.describe("Reactions and comments across the real boundaries (FEAT-012-T06.2)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("a member and a business account like and comment in separate sessions", async () => {
    const run = randomUUID().slice(0, 8);
    const [author, member, business] = await Promise.all([
      seedAccount(`Lan Author ${run}`),
      seedAccount(`Minh Member ${run}`),
      seedAccount(`Saigon Bites ${run}`, "business"),
    ]);
    const marker = `Hẻm ăn vặt ${run}`;
    const post = await publishMomentOverHttp(
      await apiAccessToken(author),
      marker,
    );
    const postId = post.postId;
    const memberToken = await apiAccessToken(member);
    const businessToken = await apiAccessToken(business);
    const memberSession = await sessions.open(member);
    const businessSession = await sessions.open(business);
    const memberPage = memberSession.page;
    const businessPage = businessSession.page;

    const readPost = async (token: string) =>
      (await momentsApi<MomentPost>(token, "GET", `/posts/${postId}`)).body;
    const readComments = async (token: string) => {
      const res = await momentsApi<{ items: MomentComment[] }>(
        token,
        "GET",
        `/posts/${postId}/comments`,
      );
      expect(res.status).toBe(200);
      return res.body.items;
    };

    await test.step("T06.2-AC-01: like as both actors, then unlike", async () => {
      await memberPage.goto("/moments");
      await businessPage.goto("/moments");
      await expectLike(memberPage, marker, false, 0);
      await expectLike(businessPage, marker, false, 0);

      await toggleLike(memberPage, marker, "PUT");
      await expectLike(memberPage, marker, true, 1);
      // The other session has not acted: its own state stays unpressed.
      await businessPage.reload();
      await expectLike(businessPage, marker, false, 1);
      await toggleLike(businessPage, marker, "PUT");
      await expectLike(businessPage, marker, true, 2);

      for (const page of [memberPage, businessPage]) {
        await page.reload();
        await expectLike(page, marker, true, 2);
      }
      expect((await readPost(memberToken)).viewer?.likedByMe).toBe(true);
      expect((await readPost(businessToken)).viewer?.likedByMe).toBe(true);

      await toggleLike(memberPage, marker, "DELETE");
      await expectLike(memberPage, marker, false, 1);

      await memberPage.reload();
      await businessPage.reload();
      await expectLike(memberPage, marker, false, 1);
      await expectLike(businessPage, marker, true, 1);
      const asMember = await readPost(memberToken);
      const asBusiness = await readPost(businessToken);
      expect(asMember).toMatchObject({ likeCount: 1 });
      expect(asMember.viewer?.likedByMe).toBe(false);
      expect(asBusiness).toMatchObject({ likeCount: 1 });
      expect(asBusiness.viewer?.likedByMe).toBe(true);
    });

    const memberText = `Quán này ngon quá! ${run}`;
    const businessText = `Mời bạn ghé Saigon Bites ${run}`;

    async function comment(page: Page, text: string) {
      await page.goto(`/moments/${postId}`);
      await page.getByRole("textbox", { name: "Viết bình luận" }).fill(text);
      const response = page.waitForResponse(
        (res) =>
          res.request().method() === "POST" &&
          new URL(res.url()).pathname === `/posts/${postId}/comments`,
      );
      await page.getByRole("button", { name: "Gửi", exact: true }).click();
      expect((await response).status()).toBe(201);
      await expect(page.getByText("Đã gửi bình luận.")).toBeAttached();
    }

    await test.step("T06.2-AC-02: comment as both actors, listed oldest first with counts", async () => {
      await comment(memberPage, memberText);
      await comment(businessPage, businessText);

      for (const page of [memberPage, businessPage]) {
        await page.goto(`/moments/${postId}`);
        const rows = commentsOf(page);
        await expect(rows).toHaveCount(2);
        await expect(rows.nth(0)).toContainText(member.displayName);
        await expect(rows.nth(0)).toContainText(memberText);
        await expect(rows.nth(1)).toContainText(business.displayName);
        await expect(rows.nth(1)).toContainText(businessText);
        await expect(
          page.getByRole("button", { name: "Đến phần bình luận, 2 bình luận" }),
        ).toBeVisible();
      }
      // The feed shows the same count.
      await memberPage.goto("/moments");
      await expect(
        feedCard(memberPage, marker).getByRole("link", {
          name: `Bình luận về khoảnh khắc của ${author.displayName}, 2 bình luận`,
        }),
      ).toBeVisible();

      const items = await readComments(memberToken);
      expect(items.map(({ text }) => text)).toEqual([memberText, businessText]);
      expect(items.map(({ author: { displayName } }) => displayName)).toEqual([
        member.displayName,
        business.displayName,
      ]);
      expect(Date.parse(items[0]!.createdAt)).toBeLessThanOrEqual(
        Date.parse(items[1]!.createdAt),
      );
      expect((await readPost(memberToken)).commentCount).toBe(2);
      // Likes were not disturbed by the comments.
      expect((await readPost(memberToken)).likeCount).toBe(1);
    });

    await test.step("T06.2-AC-03: the author deletes a comment through the dialog", async () => {
      await memberPage.goto(`/moments/${postId}`);
      await businessPage.goto(`/moments/${postId}`);
      await expect(commentsOf(businessPage)).toHaveCount(2);
      // Each actor can delete only their own comment.
      const memberDelete = memberPage.getByRole("button", {
        name: "Xóa bình luận của bạn",
      });
      await expect(memberDelete).toHaveCount(1);
      await expect(
        commentsOf(memberPage).filter({ hasText: memberText }),
      ).toBeVisible();
      await expect(
        businessPage.getByRole("button", { name: "Xóa bình luận của bạn" }),
      ).toHaveCount(1);

      await memberDelete.click();
      const dialog = memberPage.getByRole("dialog", {
        name: "Xóa bình luận này?",
      });
      await expect(dialog).toBeVisible();
      const response = memberPage.waitForResponse(
        (res) =>
          res.request().method() === "DELETE" &&
          new URL(res.url()).pathname.startsWith(`/posts/${postId}/comments/`),
      );
      await dialog.getByRole("button", { name: "Xóa", exact: true }).click();
      expect((await response).status()).toBe(204);
      await expect(dialog).toBeHidden();
      await expect(memberPage.getByText("Đã xóa bình luận.")).toBeAttached();
      await expect(commentsOf(memberPage)).toHaveCount(1);
      await expect(
        memberPage.getByRole("button", {
          name: "Đến phần bình luận, 1 bình luận",
        }),
      ).toBeVisible();

      for (const page of [memberPage, businessPage]) {
        await page.reload();
        const rows = commentsOf(page);
        await expect(rows).toHaveCount(1);
        await expect(rows.first()).toContainText(businessText);
        await expect(page.getByText(memberText)).toHaveCount(0);
        await expect(
          page.getByRole("button", { name: "Đến phần bình luận, 1 bình luận" }),
        ).toBeVisible();
      }
      for (const token of [memberToken, businessToken]) {
        expect((await readComments(token)).map(({ text }) => text)).toEqual([
          businessText,
        ]);
        expect((await readPost(token)).commentCount).toBe(1);
      }
    });
  });
});
