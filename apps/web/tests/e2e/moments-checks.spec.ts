import { expect, test, type Locator, type Page } from "@playwright/test";
import {
  generatedPosts,
  minhPost,
  post,
  richMoment,
} from "../support/publishingFixtures.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
  type Locale,
  type Theme,
} from "./support/browserChecks.ts";
import {
  mockFeed,
  mockLikes,
  mockPost,
  mockSignedIn,
  mockSignedOut,
} from "./support/publishingMocks.ts";

const viewer = { likedByMe: false, canEdit: false, canWithdraw: false };
const likedMoment = {
  ...richMoment,
  likeCount: 3,
  commentCount: 2,
  viewer: { ...viewer, likedByMe: true },
};

const text = {
  vi: {
    feed: "Khoảnh khắc",
    empty: "Chưa có khoảnh khắc nào",
    notFound: "Không tìm thấy khoảnh khắc",
    dialog: "Đăng nhập để tiếp tục",
    like: "Thích",
    comment: "Bình luận",
    lanLike: /^Thích khoảnh khắc của Lan,/,
    minhLike: /^Thích khoảnh khắc của Minh,/,
    lanComment: /^Bình luận về khoảnh khắc của Lan,/,
    skip: "Đến nội dung chính",
  },
  en: {
    feed: "Moments",
    empty: "No moments yet",
    notFound: "Moment not found",
    dialog: "Sign in to continue",
    like: "Like",
    comment: "Comment",
    lanLike: /^Like Lan's moment,/,
    minhLike: /^Like Minh's moment,/,
    lanComment: /^Comment on Lan's moment,/,
    skip: "Skip to main content",
  },
} as const;

const widths = [320, 390, 768, 1024, 1440];

/**
 * The WCAG contrast ratio of a control's text against its own background.
 * axe leaves a one-digit count unchecked as too short to judge, so the like
 * count is measured here.
 */
async function contrastOf(control: Locator) {
  const [text, background] = await control.evaluate((element) => {
    const style = getComputedStyle(element);
    return [style.color, style.backgroundColor];
  });
  const luminance = (color: string) => {
    const [r, g, b] = color
      .match(/\d+(\.\d+)?/g)!
      .slice(0, 3)
      .map(Number);
    const channel = (value: number) => {
      const c = value / 255;
      return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
    };
    return 0.2126 * channel(r!) + 0.7152 * channel(g!) + 0.0722 * channel(b!);
  };
  const [lighter, darker] = [luminance(text), luminance(background)].sort(
    (a, b) => b - a,
  );
  return (lighter! + 0.05) / (darker! + 0.05);
}

/** Moves focus with Tab until `target` has it, as a keyboard user would. */
async function tabTo(page: Page, target: Locator) {
  for (let press = 0; press < 30; press += 1) {
    await page.keyboard.press("Tab");
    if (
      await target.evaluate((element) => element === document.activeElement)
    ) {
      return;
    }
  }
  throw new Error("Tab never reached the target.");
}

for (const locale of ["vi", "en"] as Locale[]) {
  for (const theme of ["light", "dark"] as Theme[]) {
    const copy = text[locale];

    test.describe(`Moments in ${locale} ${theme}`, () => {
      test.beforeEach(async ({ page }) => {
        await setPreferences(page, locale, theme);
        await page.emulateMedia({ reducedMotion: "reduce" });
      });

      test("shows a liked post, its page and an open tooltip without serious axe violations", async ({
        page,
      }) => {
        await mockSignedIn(page);
        const posts = [likedMoment, minhPost({ viewer })];
        await mockFeed(page, posts);
        await mockLikes(page, posts);
        await mockPost(page, likedMoment);
        await page.goto("/moments");
        await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
        await expect(page.locator("html")).toHaveAttribute("lang", locale);
        const heart = page.getByRole("button", { name: copy.lanLike });
        await expect(heart).toHaveAttribute("aria-pressed", "true");
        expect(await contrastOf(heart)).toBeGreaterThanOrEqual(4.5);
        expect(
          await contrastOf(page.getByRole("button", { name: copy.minhLike })),
        ).toBeGreaterThanOrEqual(4.5);
        await expectNoSeriousViolations(page);

        await tabTo(page, heart);
        await expect(page.getByRole("tooltip")).toHaveText(copy.like);
        await expectNoSeriousViolations(page);

        await page.getByRole("link", { name: copy.lanComment }).click();
        await expect(
          page.getByRole("heading", { level: 1, name: "Lan" }),
        ).toBeFocused();
        await expectNoSeriousViolations(page);
      });

      test("shows the empty feed, Moment not found and the sign-in dialog without serious axe violations", async ({
        page,
      }) => {
        await mockSignedOut(page);
        await mockFeed(page, [post({ viewer: null })]);
        await mockPost(page, "not-found");
        await page.goto("/moments");
        await page.getByRole("button", { name: copy.lanLike }).click();
        await expect(
          page.getByRole("dialog", { name: copy.dialog }),
        ).toBeVisible();
        await expectNoSeriousViolations(page);
        await page.keyboard.press("Escape");

        await page.goto("/moments/unknown");
        await expect(
          page.getByRole("heading", { level: 1, name: copy.notFound }),
        ).toBeVisible();
        await expectNoSeriousViolations(page);

        await page.unroute("**/posts?*");
        await mockFeed(page, []);
        await page.goto("/moments");
        await expect(
          page.getByRole("heading", { level: 2, name: copy.empty }),
        ).toBeVisible();
        await expectNoSeriousViolations(page);
      });

      test("reflows the feed, a post and Moment not found at every width", async ({
        page,
      }) => {
        test.setTimeout(60_000);
        await mockSignedIn(page);
        await mockFeed(page, [
          likedMoment,
          minhPost({ viewer }),
          ...generatedPosts(3),
        ]);
        for (const width of widths) {
          await page.setViewportSize({ width, height: 900 });
          await page.unroute("**/posts/*");
          await mockPost(page, likedMoment);
          await page.goto("/moments");
          await expect(
            page.getByRole("list", { name: copy.feed }).getByRole("article"),
          ).toHaveCount(5);
          await expectNoOverflow(page);

          await page.goto(`/moments/${likedMoment.postId}`);
          await expect(
            page.getByRole("heading", { level: 1, name: "Lan" }),
          ).toBeVisible();
          await expectNoOverflow(page);

          await page.unroute("**/posts/*");
          await mockPost(page, "not-found");
          await page.goto(`/moments/${likedMoment.postId}`);
          await expect(
            page.getByRole("heading", { level: 1, name: copy.notFound }),
          ).toBeVisible();
          await expectNoOverflow(page);
        }
      });
    });
  }
}

test.describe("Moments with the keyboard and pointer", () => {
  test.beforeEach(async ({ page }) => {
    await mockSignedOut(page);
    await mockFeed(page, [post({ likeCount: 2, viewer: null }), minhPost()]);
  });

  test("names Like and Comment in tooltips on keyboard focus, hidden by Escape", async ({
    page,
  }) => {
    await page.goto("/moments");
    const heart = page.getByRole("button", { name: text.vi.lanLike });
    await expect(heart).toBeVisible();
    await page.keyboard.press("Tab");
    await expect(page.getByRole("link", { name: text.vi.skip })).toBeFocused();

    await tabTo(page, heart);
    const tooltip = page.getByRole("tooltip");
    await expect(tooltip).toHaveText("Thích");
    await page.keyboard.press("Escape");
    await expect(tooltip).toHaveCount(0);
    await expect(heart).toBeFocused();

    await page.keyboard.press("Tab");
    await expect(
      page.getByRole("link", { name: text.vi.lanComment }),
    ).toBeFocused();
    await expect(tooltip).toHaveText("Bình luận");
    await page.keyboard.press("Escape");
    await expect(tooltip).toHaveCount(0);
  });

  test("keeps a tooltip open while the pointer moves onto it", async ({
    page,
  }) => {
    await page.goto("/moments");
    const comment = page.getByRole("link", { name: text.vi.lanComment });
    await comment.hover();
    const tooltip = page.getByRole("tooltip");
    await expect(tooltip).toHaveText("Bình luận");
    // The visible bubble, not the copy kept for assistive technology.
    await page
      .locator("[data-radix-popper-content-wrapper]")
      .getByText("Bình luận")
      .first()
      .hover();
    await expect(tooltip).toHaveText("Bình luận");
    await page.mouse.move(0, 0);
    await expect(tooltip).toHaveCount(0);
  });

  test("opens the sign-in dialog with the keyboard and returns focus on Escape", async ({
    page,
  }) => {
    await page.goto("/moments");
    const heart = page.getByRole("button", { name: text.vi.lanLike });
    await tabTo(page, heart);
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: text.vi.dialog });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByRole("button", { name: "Đóng" })).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(heart).toBeFocused();
  });
});

test.describe("Moments with enlarged text", () => {
  // A wide font stands in for the Linux fonts in CI, so a local run on
  // another platform catches the same overflow.
  const enlarged =
    "html { font-size: 200%; } * { font-family: Verdana, 'DejaVu Sans', sans-serif !important; }";

  test("reflows the feed and a post at 320 CSS px with text at 200%", async ({
    page,
  }) => {
    await mockSignedOut(page);
    await mockFeed(page, [richMoment, minhPost()]);
    await mockPost(page, richMoment);
    await page.setViewportSize({ width: 320, height: 800 });
    await page.goto("/moments");
    await page.addStyleTag({ content: enlarged });
    await expect(page.getByRole("article")).toHaveCount(2);
    await expectNoOverflow(page);

    await page.getByRole("link", { name: text.vi.lanComment }).click();
    await page.addStyleTag({ content: enlarged });
    await expect(
      page.getByRole("heading", { level: 1, name: "Lan" }),
    ).toBeVisible();
    await expectNoOverflow(page);
  });

  test("keeps every sign-in dialog control reachable on a short viewport with text at 200%", async ({
    page,
  }) => {
    await mockSignedOut(page);
    await mockFeed(page, [post({ viewer: null })]);
    await page.setViewportSize({ width: 320, height: 480 });
    await page.goto("/moments");
    await page.addStyleTag({ content: enlarged });
    await page.getByRole("button", { name: text.vi.lanLike }).click();
    const dialog = page.getByRole("dialog", { name: text.vi.dialog });
    await expect(dialog).toBeVisible();
    for (const name of ["Đóng", "Để sau", "Đăng nhập"]) {
      const control = dialog.getByRole("button", { name, exact: true });
      await control.scrollIntoViewIfNeeded();
      await expect(control).toBeInViewport();
    }
  });
});
