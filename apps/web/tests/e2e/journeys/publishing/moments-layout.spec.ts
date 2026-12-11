import { randomUUID } from "node:crypto";
import {
  expect,
  test,
  type BrowserContext,
  type BrowserContextOptions,
  type Page,
} from "@playwright/test";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
  type Locale,
  type Theme,
} from "../../support/browserChecks.js";
import {
  commentOverHttp,
  likeOverHttp,
  publishDocumentOverHttp,
  richDocument,
} from "../support/moments.js";
import { announcer } from "../support/momentsBrowser.js";
import {
  apiAccessToken,
  fillSignIn,
  MemberSessions,
  seedAccount,
  type SyntheticAccount,
} from "../support/travelGroups.js";

/** The required widths, each also checked with axe. */
const widths = [320, 390, 768, 1024, 1440];
/**
 * The layout changes at 30rem, 40rem (sm), 48rem (md) and 64rem (lg), so each
 * is also checked one pixel below and at its edge.
 */
const edges = [479, 480, 639, 640, 767, 1023];
const everyWidth = [...new Set([...widths, ...edges])].sort((a, b) => a - b);

const text = {
  vi: {
    feed: "Khoảnh khắc",
    share: "Chia sẻ khoảnh khắc…",
    editor: "Nội dung khoảnh khắc",
    menu: "Thao tác khoảnh khắc",
    edit: "Sửa",
    comments: "Bình luận",
  },
  en: {
    feed: "Moments",
    share: "Share a moment…",
    editor: "Moment text",
    menu: "Moment actions",
    edit: "Edit",
    comments: "Comments",
  },
} as const;

/** A long name and an unbroken word, which widen a card the most. */
const longName = (run: string) =>
  `Nguyễn Thị Thanh Tâm Trần Hoàng Phương Anh ${run}`;
const unbroken = "Chợ".padEnd(90, "ợ") + "KhôngCóKhoảngTrắngNàoCả";

interface Fixture {
  author: SyntheticAccount;
  marker: string;
  postId: string;
}

/** Seeds a rich, liked and commented moment by an author with a long name. */
async function seedMoment(run: string): Promise<Fixture> {
  const author = await seedAccount(longName(run));
  const marker = `Sáng nay ở Sài Gòn ${run}`;
  const authorToken = await apiAccessToken(author);
  const post = await publishDocumentOverHttp(
    authorToken,
    richDocument(marker, unbroken),
  );
  for (const name of ["Minh", "Hoa", "Bao"]) {
    const reader = await seedAccount(`${name} ${run}`);
    const token = await apiAccessToken(reader);
    await likeOverHttp(token, post.postId);
    await commentOverHttp(token, post.postId, `${name}: ${unbroken}\nDòng hai`);
  }
  return { author, marker, postId: post.postId };
}

/** Signs a member in on a context that starts in the locale and theme. */
async function openMember(
  sessions: MemberSessions,
  account: SyntheticAccount,
  locale: Locale,
  theme: Theme,
  options: BrowserContextOptions = {},
): Promise<{ context: BrowserContext; page: Page }> {
  const opened = await sessions.openSignedOut({
    reducedMotion: "reduce",
    ...options,
  });
  await setPreferences(opened.page, locale, theme);
  await opened.page.goto("/signin");
  await fillSignIn(opened.page, account);
  await opened.page.waitForURL(/\/account$/);
  return opened;
}

test.describe("Moments layout, language and theme in the real UI (FEAT-012-T06.7-AC-02)", () => {
  test.describe.configure({ timeout: 240_000 });
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  for (const locale of ["vi", "en"] as Locale[]) {
    for (const theme of ["light", "dark"] as Theme[]) {
      test(`the feed, a post, the composer and an edit fit and pass axe in ${locale} ${theme}`, async () => {
        const copy = text[locale];
        const run = randomUUID().slice(0, 8);
        const { author, marker, postId } = await seedMoment(run);
        const { page } = await openMember(sessions, author, locale, theme);

        const checkWidth = async (width: number, view: string) => {
          await page.setViewportSize({ width, height: 900 });
          await expectNoOverflow(page);
          if (widths.includes(width)) {
            await expectNoViolations(page).catch((failure: Error) => {
              failure.message = `${view} at ${width}px: ${failure.message}`;
              throw failure;
            });
          }
        };

        await page.goto("/moments");
        await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
        await expect(page.locator("html")).toHaveAttribute("lang", locale);
        const card = page
          .getByRole("list", { name: copy.feed })
          .getByRole("article")
          .filter({ hasText: marker });
        await expect(card).toBeVisible();
        for (const width of everyWidth) await checkWidth(width, "feed");

        await page.getByRole("button", { name: copy.share }).click();
        await expect(
          page.getByRole("textbox", { name: copy.editor }),
        ).toBeFocused();
        for (const width of everyWidth) await checkWidth(width, "composer");

        await page.goto(`/moments/${postId}`);
        await expect(
          page.getByRole("heading", { level: 1, name: author.displayName }),
        ).toBeVisible();
        await expect(
          page
            .getByRole("region", { name: copy.comments })
            .getByRole("article"),
        ).toHaveCount(3);
        for (const width of everyWidth) await checkWidth(width, "post");

        await page.goto("/moments");
        await card.getByRole("button", { name: copy.menu }).click();
        await page.getByRole("menuitem", { name: copy.edit }).click();
        await expect(
          card.getByRole("textbox", { name: copy.editor }),
        ).toBeFocused();
        for (const width of everyWidth) await checkWidth(width, "edit");
      });
    }
  }

  test.describe("short viewports, enlarged text, touch and reduced motion", () => {
    // A wide font stands in for the Linux fonts in CI, so a local run on
    // another platform catches the same overflow.
    const enlarged =
      "html { font-size: 200%; } * { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }";

    test("every control stays reachable at 320 by 480 CSS px with text at 200%", async () => {
      const run = randomUUID().slice(0, 8);
      const { author, marker, postId } = await seedMoment(run);
      const commenter = await seedAccount(`Dung Commenter ${run}`);
      await commentOverHttp(
        await apiAccessToken(commenter),
        postId,
        `Hay quá ${run}`,
      );
      const { page } = await openMember(sessions, author, "vi", "light");
      await page.setViewportSize({ width: 320, height: 480 });

      const reachable = async (
        scope: ReturnType<Page["locator"]>,
        names: string[],
      ) => {
        for (const name of names) {
          const control = scope.getByRole("button", { name, exact: true });
          await control.scrollIntoViewIfNeeded();
          await expect(control).toBeInViewport();
        }
      };

      await page.goto("/moments");
      await page.addStyleTag({ content: enlarged });
      await expectNoOverflow(page);
      const card = page
        .getByRole("list", { name: "Khoảnh khắc" })
        .getByRole("article")
        .filter({ hasText: marker });
      await expect(card).toBeVisible();

      // The composer's publish and cancel buttons.
      await page.getByRole("button", { name: "Chia sẻ khoảnh khắc…" }).click();
      await expectNoOverflow(page);
      await reachable(page.locator("main"), ["Đăng", "Hủy"]);
      await page.getByRole("button", { name: "Hủy", exact: true }).click();

      // The withdraw dialog, which scrolls inside itself.
      await card.getByRole("button", { name: "Thao tác khoảnh khắc" }).click();
      await page.getByRole("menuitem", { name: "Gỡ khoảnh khắc" }).click();
      const withdraw = page.getByRole("dialog", {
        name: "Gỡ khoảnh khắc này?",
      });
      await expect(withdraw).toBeVisible();
      await reachable(withdraw, ["Đóng", "Hủy", "Gỡ khoảnh khắc"]);
      await page.keyboard.press("Escape");

      // The post page and its comment dialog.
      await page.goto(`/moments/${postId}`);
      await page.addStyleTag({ content: enlarged });
      await expectNoOverflow(page);
      const commentSession = await openMember(
        sessions,
        commenter,
        "vi",
        "light",
      );
      const page2 = commentSession.page;
      await page2.setViewportSize({ width: 320, height: 480 });
      await page2.goto(`/moments/${postId}`);
      await page2.addStyleTag({ content: enlarged });
      await expectNoOverflow(page2);
      await page2
        .getByRole("button", { name: "Xóa bình luận của bạn" })
        .click();
      const remove = page2.getByRole("dialog", { name: "Xóa bình luận này?" });
      await expect(remove).toBeVisible();
      await reachable(remove, ["Đóng", "Hủy", "Xóa"]);
    });

    test("like and the moment menu work by touch, and reduced motion leaves nothing animating", async () => {
      const run = randomUUID().slice(0, 8);
      const { author, marker } = await seedMoment(run);
      const { page } = await openMember(sessions, author, "vi", "light", {
        hasTouch: true,
        isMobile: true,
        viewport: { width: 390, height: 800 },
      });
      expect(
        await page.evaluate(
          () => matchMedia("(prefers-reduced-motion: reduce)").matches,
        ),
      ).toBe(true);
      await page.goto("/moments");
      const card = page
        .getByRole("list", { name: "Khoảnh khắc" })
        .getByRole("article")
        .filter({ hasText: marker });
      const like = card.getByRole("button", {
        name: /^Thích khoảnh khắc của .+, \d+ lượt thích$/,
      });
      await expect(like).toHaveAccessibleName(/, 3 lượt thích$/);
      await like.tap();
      await expect(like).toHaveAttribute("aria-pressed", "true");
      await expect(like).toHaveAccessibleName(/, 4 lượt thích$/);
      await expect(announcer(page)).toHaveText("Đã thích.");

      await card.getByRole("button", { name: "Thao tác khoảnh khắc" }).tap();
      const menuitem = page.getByRole("menuitem", { name: "Sửa" });
      await expect(menuitem).toBeVisible();
      await menuitem.tap();
      await expect(
        card.getByRole("textbox", { name: "Nội dung khoảnh khắc" }),
      ).toBeVisible();
      await expectNoOverflow(page);
      // No animation is left running while the page is at rest.
      expect(
        await page.evaluate(
          () =>
            document
              .getAnimations()
              .filter((animation) => animation.playState === "running").length,
        ),
      ).toBe(0);
    });
  });
});
