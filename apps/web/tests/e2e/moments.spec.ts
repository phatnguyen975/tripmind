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
import { mockFeed, mockSignedOut } from "./support/publishingMocks.ts";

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
      page.getByRole("link", {
        name: /^Bình luận về khoảnh khắc của Author 9,/,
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
