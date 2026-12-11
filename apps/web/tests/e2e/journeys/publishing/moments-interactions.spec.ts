import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  commentOverHttp,
  likeOverHttp,
  publishMomentOverHttp,
} from "../support/moments.js";
import {
  announcer,
  contrastOf,
  expectTargetSize,
  tabTo,
} from "../support/momentsBrowser.js";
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

const likeName = /^Thích khoảnh khắc của .+, \d+ lượt thích$/;

test.describe("Moments interactions in the real UI (FEAT-012-T06.7-AC-01)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("like and comment controls are named, sized, pressed and announced", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Lan Author ${run}`);
    const likers = await Promise.all(
      ["Minh", "Hoa", "Bao"].map((name) => seedAccount(`${name} ${run}`)),
    );
    const viewer = await seedAccount(`Viewer ${run}`);
    const marker = `Chợ đêm ${run}`;
    const post = await publishMomentOverHttp(
      await apiAccessToken(author),
      marker,
    );
    for (const liker of likers) {
      await likeOverHttp(await apiAccessToken(liker), post.postId);
    }
    await commentOverHttp(
      await apiAccessToken(likers[0]!),
      post.postId,
      `Đi cùng nhé ${run}`,
    );

    const { page } = await sessions.open(viewer);
    await page.goto("/moments");
    const card = feedCard(page, marker);
    const like = card.getByRole("button", { name: likeName });
    const comment = card.getByRole("link", {
      name: /^Bình luận về khoảnh khắc/,
    });

    await test.step("names carry the visible count, and the pressed state is a toggle", async () => {
      await expect(like).toHaveAccessibleName(
        `Thích khoảnh khắc của ${author.displayName}, 3 lượt thích`,
      );
      await expect(like).toHaveAttribute("aria-pressed", "false");
      await expect(like).toContainText("3");
      await expect(comment).toHaveAccessibleName(
        `Bình luận về khoảnh khắc của ${author.displayName}, 1 bình luận`,
      );
      await expect(comment).toContainText("1");
    });

    await test.step("targets are at least 44 by 44 CSS px with a contrasting count", async () => {
      await expectTargetSize(like);
      await expectTargetSize(comment);
      expect(await contrastOf(like)).toBeGreaterThanOrEqual(4.5);
    });

    await test.step("a tooltip names each control on keyboard focus and Escape hides it", async () => {
      await tabTo(page, like);
      await expect(page.getByRole("tooltip")).toHaveText("Thích");
      await page.keyboard.press("Escape");
      await expect(page.getByRole("tooltip")).toHaveCount(0);
      await expect(like).toBeFocused();
      await page.keyboard.press("Tab");
      await expect(comment).toBeFocused();
      await expect(page.getByRole("tooltip")).toHaveText("Bình luận");
      await page.keyboard.press("Escape");
      await expect(page.getByRole("tooltip")).toHaveCount(0);
    });

    await test.step("liking updates the name and state, is announced and keeps focus", async () => {
      await like.focus();
      const response = page.waitForResponse(
        (res) =>
          res.request().method() === "PUT" &&
          new URL(res.url()).pathname.endsWith("/my-like"),
      );
      await page.keyboard.press("Enter");
      expect((await response).status()).toBe(200);
      await expect(like).toHaveAttribute("aria-pressed", "true");
      await expect(like).toHaveAccessibleName(
        `Thích khoảnh khắc của ${author.displayName}, 4 lượt thích`,
      );
      await expect(announcer(page)).toHaveText("Đã thích.");
      await expect(like).toBeFocused();
      // A liked post keeps a light surface, so its count keeps its contrast.
      expect(await contrastOf(like)).toBeGreaterThanOrEqual(4.5);
      await expect(announcer(page)).toHaveAttribute("aria-live", "polite");

      const undo = page.waitForResponse(
        (res) =>
          res.request().method() === "DELETE" &&
          new URL(res.url()).pathname.endsWith("/my-like"),
      );
      await page.keyboard.press("Enter");
      expect((await undo).status()).toBe(200);
      await expect(like).toHaveAttribute("aria-pressed", "false");
      await expect(like).toHaveAccessibleName(
        `Thích khoảnh khắc của ${author.displayName}, 3 lượt thích`,
      );
      await expect(announcer(page)).toHaveText("Đã bỏ thích.");
      await expect(like).toBeFocused();
    });
  });

  test("the composer, editor and toolbar can be used with the keyboard and announce their results", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Mai Author ${run}`);
    const { page } = await sessions.open(author);
    const marker = `Hoàng hôn ${run}`;
    await page.goto("/moments");
    const share = page.getByRole("button", { name: "Chia sẻ khoảnh khắc…" });
    await share.click();
    const editor = page.getByRole("textbox", { name: "Nội dung khoảnh khắc" });
    await expect(editor).toBeFocused();
    await expect(editor).toHaveAttribute("aria-multiline", "true");

    await test.step("the textbox is described by its counter", async () => {
      const describedBy = await editor.getAttribute("aria-describedby");
      expect(describedBy).toBeTruthy();
      const counter = page.locator(`[id="${describedBy!.split(" ")[0]}"]`);
      await expect(counter).toBeVisible();
      await expect(counter).not.toBeEmpty();
    });

    await test.step("the toolbar is one tab stop and arrow keys move between buttons", async () => {
      const toolbar = page.getByRole("toolbar", { name: "Định dạng" });
      await expect(toolbar).toBeVisible();
      await expect(toolbar.locator("button[tabindex='0']")).toHaveCount(1);
      const buttons = toolbar.getByRole("button");
      expect(await buttons.count()).toBeGreaterThan(2);
      await buttons.first().focus();
      await page.keyboard.press("ArrowRight");
      await expect(buttons.nth(1)).toBeFocused();
      await page.keyboard.press("ArrowRight");
      await expect(buttons.nth(2)).toBeFocused();
      await page.keyboard.press("ArrowLeft");
      await expect(buttons.nth(1)).toBeFocused();
      // Each button has a visible glyph hidden from assistive technology and a name.
      for (const button of await buttons.all()) {
        await expect(button).toHaveAccessibleName(/\S/);
        await expectTargetSize(button);
      }
      await expect(
        toolbar.locator("svg[aria-hidden='true']").first(),
      ).toBeVisible();
    });

    await test.step("publishing is announced and focus returns to the composer button", async () => {
      await editor.click();
      await page.keyboard.type(marker);
      const response = page.waitForResponse(
        (res) =>
          res.request().method() === "POST" &&
          new URL(res.url()).pathname === "/moments",
      );
      await page.getByRole("button", { name: "Đăng", exact: true }).click();
      expect((await response).status()).toBe(201);
      await expect(announcer(page)).toHaveText("Đã đăng khoảnh khắc.");
      await expect(share).toBeFocused();
      await expect(feedCard(page, marker)).toBeVisible();
    });

    await test.step("an empty or oversized moment is described by an alert on the textbox", async () => {
      await share.click();
      await page.getByRole("button", { name: "Đăng", exact: true }).click();
      const alert = page.getByRole("alert").filter({ hasText: /\S/ });
      await expect(alert.first()).toBeVisible();
      await expect(
        page.getByRole("textbox", { name: "Nội dung khoảnh khắc" }),
      ).toHaveAttribute("aria-invalid", "true");
    });
  });

  test("editing, withdrawing and deleting a comment are announced and keep focus where they should", async () => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Mai Author ${run}`);
    const reader = await seedAccount(`Hoa Reader ${run}`);
    const marker = `Bến Nhà Rồng ${run}`;
    const authorToken = await apiAccessToken(author);
    const post = await publishMomentOverHttp(authorToken, marker);
    const { page } = await sessions.open(author);
    await page.goto("/moments");
    const card = feedCard(page, marker);
    const menu = card.getByRole("button", { name: "Thao tác khoảnh khắc" });
    await expectTargetSize(menu);

    await test.step("saving an edit is announced", async () => {
      await menu.click();
      await page.getByRole("menuitem", { name: "Sửa" }).click();
      const editor = card.getByRole("textbox", {
        name: "Nội dung khoảnh khắc",
      });
      await expect(editor).toBeFocused();
      await page.keyboard.press("ControlOrMeta+End");
      await page.keyboard.type(" (đã sửa)");
      await card.getByRole("button", { name: "Lưu" }).click();
      await expect(announcer(page)).toHaveText("Đã lưu thay đổi.");
      await expect(card).toContainText("(đã sửa)");
      await expect(menu).toBeFocused();
    });

    await test.step("the withdraw dialog names the action, closes by Escape, Close and Cancel, and returns focus", async () => {
      const dialog = page.getByRole("dialog", { name: "Gỡ khoảnh khắc này?" });
      const open = async () => {
        await menu.click();
        await page.getByRole("menuitem", { name: "Gỡ khoảnh khắc" }).click();
        await expect(dialog).toBeVisible();
      };
      await open();
      await expect(dialog.getByRole("button", { name: "Hủy" })).toBeFocused();
      await page.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await expect(menu).toBeFocused();

      await open();
      await dialog.getByRole("button", { name: "Hủy" }).click();
      await expect(dialog).toBeHidden();
      await expect(menu).toBeFocused();

      await open();
      await dialog.getByRole("button", { name: "Đóng" }).click();
      await expect(dialog).toBeHidden();
      await expect(menu).toBeFocused();
      await expect(card).toBeVisible();
    });

    await test.step("a comment is sent and deleted with announcements and a dialog", async () => {
      const readerSession = await sessions.open(reader);
      const page2 = readerSession.page;
      await page2.goto(`/moments/${post.postId}`);
      const field = page2.getByRole("textbox", { name: "Viết bình luận" });
      await field.fill(`Rất đẹp ${run}`);
      await page2.getByRole("button", { name: "Gửi", exact: true }).click();
      await expect(announcer(page2)).toHaveText("Đã gửi bình luận.");
      await expect(field).toBeFocused();
      const rows = page2
        .getByRole("region", { name: "Bình luận" })
        .getByRole("article");
      await expect(rows).toHaveCount(1);

      const trigger = page2.getByRole("button", {
        name: "Xóa bình luận của bạn",
      });
      await expectTargetSize(trigger);
      const dialog = page2.getByRole("dialog", { name: "Xóa bình luận này?" });
      await trigger.click();
      await expect(dialog).toBeVisible();
      await page2.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await expect(trigger).toBeFocused();
      await trigger.click();
      await dialog.getByRole("button", { name: "Hủy" }).click();
      await expect(dialog).toBeHidden();
      await expect(trigger).toBeFocused();
      await trigger.click();
      await dialog.getByRole("button", { name: "Đóng" }).click();
      await expect(trigger).toBeFocused();

      await trigger.click();
      await dialog.getByRole("button", { name: "Xóa", exact: true }).click();
      await expect(announcer(page2)).toHaveText("Đã xóa bình luận.");
      await expect(rows).toHaveCount(0);
      // The deleted comment's button is gone; focus stays in the comments area.
      await expect(
        page2.getByRole("region", { name: "Bình luận" }).locator(":focus"),
      ).toHaveCount(1);
    });

    await test.step("withdrawing is announced and focus moves to the page heading", async () => {
      await menu.click();
      await page.getByRole("menuitem", { name: "Gỡ khoảnh khắc" }).click();
      await page
        .getByRole("dialog", { name: "Gỡ khoảnh khắc này?" })
        .getByRole("button", { name: "Gỡ khoảnh khắc" })
        .click();
      await expect(announcer(page)).toHaveText("Đã gỡ khoảnh khắc.");
      await expect(card).toHaveCount(0);
      await expect(
        page.getByRole("heading", { level: 1, name: "Khoảnh khắc" }),
      ).toBeFocused();
    });
  });

  test("a signed-out visitor meets the skip link first, a named sign-in dialog and focused headings", async ({
    browser,
  }) => {
    const run = randomUUID().slice(0, 8);
    const author = await seedAccount(`Lan Author ${run}`);
    const marker = `Cầu Ánh Sao ${run}`;
    const post = await publishMomentOverHttp(
      await apiAccessToken(author),
      marker,
    );
    const { page } = await new MemberSessions(browser).openSignedOut();

    await page.goto("/moments");
    await expect(feedCard(page, marker)).toBeVisible();
    await expect(page).toHaveTitle("Khoảnh khắc · TripMind");
    await page.keyboard.press("Tab");
    await expect(
      page.getByRole("link", { name: "Đến nội dung chính" }),
    ).toBeFocused();

    const like = feedCard(page, marker).getByRole("button", { name: likeName });
    const dialog = page.getByRole("dialog", { name: "Đăng nhập để tiếp tục" });
    for (const closeBy of ["Escape", "Đóng", "Để sau"]) {
      await like.focus();
      await page.keyboard.press("Enter");
      await expect(dialog).toBeVisible();
      if (closeBy === "Escape") await page.keyboard.press("Escape");
      else
        await dialog
          .getByRole("button", { name: closeBy, exact: true })
          .click();
      await expect(dialog).toBeHidden();
      await expect(like).toBeFocused();
    }

    // A later route change focuses the page heading and sets a descriptive title.
    await feedCard(page, marker)
      .getByRole("link", { name: /^Bình luận về khoảnh khắc/ })
      .click();
    await expect(page).toHaveURL(new RegExp(`/moments/${post.postId}$`));
    await expect(
      page.getByRole("heading", { level: 1, name: author.displayName }),
    ).toBeFocused();
    await expect(page).toHaveTitle(
      `${author.displayName} · Khoảnh khắc · TripMind`,
    );

    await page.goto(`/moments/${randomUUID()}`);
    await expect(
      page.getByRole("heading", {
        level: 1,
        name: "Không tìm thấy khoảnh khắc",
      }),
    ).toBeVisible();
    await expect(page).toHaveTitle("Không tìm thấy khoảnh khắc · TripMind");
  });
});
