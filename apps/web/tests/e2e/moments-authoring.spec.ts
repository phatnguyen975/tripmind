import { expect, test, type Locator, type Page } from "@playwright/test";
import { paragraph, post } from "../support/publishingFixtures.ts";
import {
  expectNoOverflow,
  expectNoViolations,
  setPreferences,
} from "./support/browserChecks.ts";
import { mockFeed, mockPost, mockSignedIn } from "./support/publishingMocks.ts";

const owned = post({
  content: paragraph("An original moment"),
  viewer: { canEdit: true, canWithdraw: true, likedByMe: false },
});
const latest = { ...owned, revision: 2, content: paragraph("A newer version") };
const detail = `/moments/${owned.postId}`;
const labels = {
  en: {
    share: "Share a moment…",
    field: "Moment text",
    publish: "Publish",
    menu: "Moment actions",
    edit: "Edit",
    save: "Save",
    keep: "Keep my edit",
    withdraw: "Withdraw moment",
    cancel: "Cancel",
  },
  vi: {
    share: "Chia sẻ khoảnh khắc…",
    field: "Nội dung khoảnh khắc",
    publish: "Đăng",
    menu: "Thao tác khoảnh khắc",
    edit: "Sửa",
    save: "Lưu",
    keep: "Giữ bản của tôi",
    withdraw: "Gỡ khoảnh khắc",
    cancel: "Hủy",
  },
};

async function openWithKeyboard(page: Page, control: Locator) {
  for (let step = 0; step < 40; step += 1) {
    if (
      await control.evaluate((element) => element === document.activeElement)
    ) {
      await page.keyboard.press("Enter");
      return;
    }
    await page.keyboard.press("Tab");
  }
  await expect(control).toBeFocused();
  await page.keyboard.press("Enter");
}

test.describe("Moment authoring accessibility and layout", () => {
  for (const locale of ["vi", "en"] as const) {
    for (const theme of ["light", "dark"] as const) {
      test(`${locale} in ${theme}`, async ({ page }) => {
        const copy = labels[locale];
        await setPreferences(page, locale, theme);
        await page.emulateMedia({ reducedMotion: "reduce" });
        await mockSignedIn(page);
        await mockFeed(page, [owned]);
        await page.route(`**/moments/${owned.postId}`, (route) =>
          route.fulfill({
            status: 409,
            contentType: "application/problem+json",
            json: {
              type: "urn:tripmind:problem:post-revision-stale",
              status: 409,
              title: "Stale revision",
              detail: "Review the latest version.",
              currentPost: latest,
            },
          }),
        );
        await page.setViewportSize({ width: 320, height: 480 });
        await page.goto("/moments");
        await openWithKeyboard(
          page,
          page.getByRole("button", { name: copy.share }),
        );
        const composer = page.getByRole("textbox", { name: copy.field });
        await expect(composer).toBeFocused();
        await expect(composer).toHaveAccessibleDescription(/0\/5[.,]000/);
        const tools = page.getByRole("toolbar").getByRole("button");
        const firstTool = tools.first();
        await firstTool.hover();
        await expect(firstTool).toHaveCSS("cursor", "pointer");
        const offset = await firstTool.evaluate((button) => {
          const control = button.getBoundingClientRect();
          const icon = button.querySelector("svg")!.getBoundingClientRect();
          return [
            icon.left + icon.width / 2 - control.left - control.width / 2,
            icon.top + icon.height / 2 - control.top - control.height / 2,
          ];
        });
        expect(offset[0]).toBeCloseTo(0);
        expect(offset[1]).toBeCloseTo(0);
        await page.keyboard.press("Shift+Tab");
        await expect(tools.first()).toBeFocused();
        await page.keyboard.press("ArrowRight");
        await expect(tools.nth(1)).toBeFocused();
        await expect(tools.nth(1)).toHaveCSS("outline-style", "solid");
        await page.keyboard.press("ArrowLeft");
        await expect(tools.first()).toBeFocused();
        await openWithKeyboard(
          page,
          page.getByRole("button", { name: copy.publish, exact: true }),
        );
        await expect(composer).toHaveAttribute("aria-invalid", "true");
        await expect(composer).toHaveAccessibleDescription(/0\/5[.,]000\s+\S/);
        await expectNoViolations(page);
        for (const width of [320, 390, 768, 1024, 1440]) {
          await page.setViewportSize({ width, height: 480 });
          await expectNoOverflow(page);
        }
        await page.setViewportSize({ width: 320, height: 480 });
        const menu = page.getByRole("button", { name: copy.menu });
        const editItem = page.getByRole("menuitem", { name: copy.edit });
        await openWithKeyboard(page, menu);
        await expect(editItem).toBeFocused();
        await page.keyboard.press("Enter");
        const card = page.getByRole("article", { name: "Lan" });
        const editor = card.getByRole("textbox", { name: copy.field });
        await expect(editor).toBeFocused();
        await openWithKeyboard(
          page,
          card.getByRole("button", { name: copy.save }),
        );
        const keep = card.getByRole("button", { name: copy.keep });
        await expect(keep).toBeFocused();
        await expect(card.getByRole("alert")).toContainText("A newer version");
        await expectNoViolations(page);
        await page.keyboard.press("Enter");
        await expect(editor).toBeFocused();
        await openWithKeyboard(
          page,
          card.getByRole("button", { name: copy.cancel }),
        );
        await expect(menu).toBeFocused();
        await page.keyboard.press("Enter");
        await expect(editItem).toBeFocused();
        await page.keyboard.press("ArrowDown");
        await expect(
          page.getByRole("menuitem", { name: copy.withdraw }),
        ).toBeFocused();
        await page.keyboard.press("Enter");
        const dialog = page.getByRole("dialog");
        await expect(dialog).toBeVisible();
        await expect(dialog).toHaveAccessibleDescription(/\S+/);
        await expect(
          dialog.getByRole("button", { name: copy.cancel }),
        ).toBeFocused();
        await expectNoOverflow(page);
        await expectNoViolations(page);
        await page.keyboard.press("Escape");
        await expect(menu).toBeFocused();
      });
    }
  }
});

for (const onDetail of [false, true]) {
  test(`loads the editor on demand on the ${onDetail ? "detail page" : "feed"}`, async ({
    page,
  }) => {
    await setPreferences(page, "en", "light");
    await mockSignedIn(page);
    await mockFeed(page, [owned]);
    await mockPost(page, owned);
    const modules: string[] = [];
    page.on("request", (request) => {
      const path = new URL(request.url()).pathname;
      if (/MomentEditor|momentExtensions|tiptap/.test(path)) modules.push(path);
    });
    await page.goto(onDetail ? detail : "/moments");
    await expect(page.getByText("An original moment")).toBeVisible();
    expect(modules).toEqual([]);
    if (onDetail) {
      await page.getByRole("button", { name: labels.en.menu }).click();
      await page.getByRole("menuitem", { name: labels.en.edit }).click();
    } else {
      await page.getByRole("button", { name: labels.en.share }).click();
    }
    await expect(
      page.getByRole("textbox", { name: labels.en.field }),
    ).toBeFocused();
    expect(modules.some((path) => path.endsWith("/MomentEditor.tsx"))).toBe(
      true,
    );
    expect(modules.some((path) => /tiptap/.test(path))).toBe(true);
  });
}

test.describe("Narrow touch authoring", () => {
  test.use({
    hasTouch: true,
    isMobile: true,
    viewport: { width: 390, height: 520 },
  });
  test("publishes and withdraws with focus and announcements", async ({
    page,
  }) => {
    const copy = labels.en;
    await setPreferences(page, "en", "light");
    await mockSignedIn(page);
    await mockFeed(page, []);
    await page.route("**/moments", (route) =>
      route.request().method() === "POST"
        ? route.fulfill({ status: 201, json: owned })
        : route.fallback(),
    );
    await page.route(`**/moments/${owned.postId}`, (route) =>
      route.fulfill({ status: 204 }),
    );
    await page.goto("/moments");
    const share = page.getByRole("button", { name: copy.share });
    await share.tap();
    await page
      .getByRole("textbox", { name: copy.field })
      .fill("An original moment");
    await page.getByRole("button", { name: copy.publish, exact: true }).tap();
    const live = page.getByTestId("moments-announcer");
    await expect(live).toHaveAttribute("aria-live", "polite");
    await expect(live).toHaveText("Moment published.");
    await expect(share).toBeFocused();
    await page.getByRole("button", { name: copy.menu }).tap();
    await page.getByRole("menuitem", { name: copy.withdraw }).tap();
    await openWithKeyboard(
      page,
      page.getByRole("dialog").getByRole("button", { name: copy.withdraw }),
    );
    await expect(live).toHaveText("Moment withdrawn.");
    await expect(
      page.getByRole("heading", { name: "Moments", exact: true }),
    ).toBeFocused();
  });
});
