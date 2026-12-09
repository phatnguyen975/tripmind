import { expect, test } from "@playwright/test";
import {
  generatedPosts,
  minhPost,
  post,
} from "../support/publishingFixtures.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
} from "./support/browserChecks.ts";
import {
  mockFeed,
  mockLikes,
  mockPost,
  mockSignedIn,
  mockSignedOut,
} from "./support/publishingMocks.ts";

// A moment using every supported format, with a long link that must wrap.
const richMoment = post({
  editedAt: "2026-12-09T04:00:00Z",
  content: {
    type: "doc",
    content: [
      {
        type: "heading",
        attrs: { level: 2 },
        content: [{ type: "text", text: "Breakfast walk" }],
      },
      {
        type: "paragraph",
        content: [
          { type: "text", text: "Bánh mì at dawn, " },
          {
            type: "text",
            text: "best in District 1",
            marks: [{ type: "bold" }],
          },
        ],
      },
      {
        type: "bulletList",
        content: [
          {
            type: "listItem",
            content: [
              {
                type: "paragraph",
                content: [
                  {
                    type: "text",
                    text: "https://example.com/a-very-long-food-stall-map-address-that-must-wrap",
                    marks: [
                      {
                        type: "link",
                        attrs: { href: "https://example.com/food" },
                      },
                    ],
                  },
                ],
              },
            ],
          },
        ],
      },
      {
        type: "blockquote",
        content: [
          { type: "paragraph", content: [{ type: "text", text: "Worth it." }] },
        ],
      },
    ],
  },
});

test.describe("Moments feed", () => {
  test.beforeEach(async ({ page }) => {
    await mockSignedOut(page);
  });

  test("shows the feed to a signed-out traveler without serious axe violations", async ({
    page,
  }) => {
    await mockFeed(page, [richMoment, minhPost(), ...generatedPosts(12)]);
    await page.goto("/moments");
    const list = page.getByRole("list", { name: "Khoảnh khắc" });
    await expect(list.getByRole("article")).toHaveCount(10);
    await expect(
      page.getByRole("heading", { level: 3, name: "Breakfast walk" }),
    ).toBeVisible();
    await expectNoSeriousViolations(page);

    await page.getByRole("button", { name: "Xem thêm" }).click();
    await expect(list.getByRole("article")).toHaveCount(14);
    await expect(
      page.getByRole("button", {
        name: /^Thích khoảnh khắc của Author 9,/,
      }),
    ).toBeFocused();
    await expect(page.getByText("Đã hiển thị tất cả.")).toBeVisible();
  });

  test("keeps the skip link first on the first load", async ({ page }) => {
    await mockFeed(page, [richMoment]);
    await page.goto("/moments");
    await expect(page.getByRole("article")).toHaveCount(1);
    await page.keyboard.press("Tab");
    await expect(
      page.getByRole("link", { name: "Đến nội dung chính" }),
    ).toBeFocused();
  });

  for (const width of [320, 1440]) {
    test(`reflows without horizontal overflow at ${width} CSS px`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 900 });
      await mockFeed(page, [richMoment, minhPost()]);
      await page.goto("/moments");
      await expect(page.getByRole("article")).toHaveCount(2);
      await expectNoOverflow(page);
    });
  }

  test("shows the empty and error states without serious axe violations", async ({
    page,
  }) => {
    await mockFeed(page, []);
    await page.goto("/moments");
    await expect(
      page.getByRole("heading", { name: "Chưa có khoảnh khắc nào" }),
    ).toBeVisible();
    await expectNoSeriousViolations(page);

    await page.unroute("**/posts?*");
    await mockFeed(page, "error");
    await page.reload();
    await expect(
      page.getByRole("alert").getByRole("heading", {
        name: "Không tải được khoảnh khắc",
      }),
    ).toBeVisible();
    await expectNoSeriousViolations(page);
  });
});

test.describe("Liking moments", () => {
  const viewer = { likedByMe: false, canEdit: false, canWithdraw: false };

  test("likes and unlikes with the keyboard, with a liked post free of serious axe violations", async ({
    page,
  }) => {
    await mockSignedIn(page);
    const posts = [post({ likeCount: 2, viewer }), minhPost({ viewer })];
    await mockFeed(page, posts);
    await mockLikes(page, posts);
    await page.goto("/moments");
    const heart = page.getByRole("button", {
      name: "Thích khoảnh khắc của Lan, 2 lượt thích",
    });
    await heart.focus();
    await expect(page.getByRole("tooltip")).toHaveText("Thích");
    await page.keyboard.press("Escape");
    await expect(page.getByRole("tooltip")).toHaveCount(0);

    await page.keyboard.press("Enter");
    const likedHeart = page.getByRole("button", {
      name: "Thích khoảnh khắc của Lan, 3 lượt thích",
    });
    await expect(likedHeart).toHaveAttribute("aria-pressed", "true");
    await expect(likedHeart).toBeFocused();
    await expect(page.getByTestId("moments-announcer")).toHaveText("Đã thích.");
    await expectNoSeriousViolations(page);

    await page.keyboard.press("Enter");
    await expect(heart).toHaveAttribute("aria-pressed", "false");
  });

  test("offers sign-in to a signed-out traveler, free of serious axe violations", async ({
    page,
  }) => {
    await mockSignedOut(page);
    await mockFeed(page, [post({ likeCount: 2 })]);
    await page.goto("/moments");
    const heart = page.getByRole("button", {
      name: "Thích khoảnh khắc của Lan, 2 lượt thích",
    });
    await heart.click();
    const dialog = page.getByRole("dialog", { name: "Đăng nhập để tiếp tục" });
    await expect(dialog).toBeVisible();
    await expectNoSeriousViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toHaveCount(0);
    await expect(heart).toBeFocused();
  });
});

test.describe("A single moment", () => {
  test.beforeEach(async ({ page }) => {
    await mockSignedOut(page);
  });

  test("opens from the feed with the author heading focused, free of serious axe violations", async ({
    page,
  }) => {
    await mockFeed(page, [richMoment, minhPost()]);
    await mockPost(page, richMoment);
    await page.goto("/moments");
    await page
      .getByRole("link", { name: /^Bình luận về khoảnh khắc của Lan,/ })
      .click();
    await expect(
      page.getByRole("heading", { level: 1, name: "Lan" }),
    ).toBeFocused();
    await expect(page).toHaveTitle("Lan · Khoảnh khắc · TripMind");
    await expect(
      page.getByRole("heading", { level: 2, name: "Breakfast walk" }),
    ).toBeVisible();
    await expectNoSeriousViolations(page);

    await page.getByRole("button", { name: /^Đến phần bình luận,/ }).click();
    await expect(
      page.getByRole("heading", { level: 2, name: "Bình luận" }),
    ).toBeFocused();
  });

  for (const width of [320, 1440]) {
    test(`reflows the moment and the not-found page at ${width} CSS px`, async ({
      page,
    }) => {
      await page.setViewportSize({ width, height: 900 });
      await mockPost(page, richMoment);
      await page.goto(`/moments/${richMoment.postId}`);
      await expect(
        page.getByRole("heading", { level: 1, name: "Lan" }),
      ).toBeVisible();
      await expectNoOverflow(page);

      await page.unroute("**/posts/*");
      await mockPost(page, "not-found");
      await page.reload();
      await expect(
        page.getByRole("heading", {
          level: 1,
          name: "Không tìm thấy khoảnh khắc",
        }),
      ).toBeVisible();
      await expectNoOverflow(page);
    });
  }

  test("shows Moment not found without serious axe violations", async ({
    page,
  }) => {
    await mockPost(page, "not-found");
    await page.goto("/moments/unknown");
    await expect(
      page.getByRole("heading", {
        level: 1,
        name: "Không tìm thấy khoảnh khắc",
      }),
    ).toBeVisible();
    await expectNoSeriousViolations(page);
  });
});
