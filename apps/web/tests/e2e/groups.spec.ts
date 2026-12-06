import { expect, test } from "@playwright/test";
import { expectNoSeriousViolations } from "./support/browserChecks.js";

test("a member opens their groups from the header with a keyboard", async ({
  page,
}) => {
  await page.route("**/accounts/session/renewal", (route) =>
    route.fulfill({
      json: {
        outcome: "signedIn",
        accessToken: "test",
        expiresIn: 3600,
        account: {
          id: "member-1",
          role: "member",
          displayName: "Linh",
          avatarUrl: null,
        },
      },
    }),
  );
  await page.route("**/groups?*", (route) =>
    route.fulfill({
      json: {
        items: [
          { groupId: "one", name: "Hà Nội", isOrganizer: true, memberCount: 2 },
        ],
        nextCursor: null,
      },
    }),
  );
  await page.goto("/places");
  const groups = page.getByRole("link", { name: "Nhóm", exact: true });
  await groups.focus();
  await page.keyboard.press("Enter");
  const heading = page.getByRole("heading", { name: "Nhóm của bạn" });
  await expect(heading).toBeFocused();
  await expect(page).toHaveTitle("Nhóm của bạn · TripMind");
  const card = page.getByRole("link", { name: "Hà Nội" });
  await expect(card).toBeVisible();
  await card.focus();
  await expect(card).toBeFocused();
  await expect(
    page.getByRole("combobox", { name: "Ngôn ngữ · Tiếng Việt" }),
  ).toBeVisible();
  await expect(
    page.getByRole("combobox", { name: /Giao diện ·/ }),
  ).toBeVisible();
  await expectNoSeriousViolations(page);
  for (const width of [320, 390, 480, 1280]) {
    await page.setViewportSize({ width, height: 800 });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    if (width >= 390) {
      const linkBox = await groups.boundingBox();
      const preferenceBox = await page
        .getByRole("combobox", { name: "Ngôn ngữ · Tiếng Việt" })
        .boundingBox();
      expect(linkBox?.y).toBe(preferenceBox?.y);
    }
  }
});

test("shows the English route and current preferences", async ({ page }) => {
  await page.addInitScript(() => localStorage.setItem("tripmind-locale", "en"));
  await page.route("**/accounts/session/renewal", (route) =>
    route.fulfill({
      json: {
        outcome: "signedIn",
        accessToken: "test",
        expiresIn: 3600,
        account: {
          id: "member-1",
          role: "member",
          displayName: "Linh",
          avatarUrl: null,
        },
      },
    }),
  );
  await page.route("**/groups?*", (route) =>
    route.fulfill({ json: { items: [], nextCursor: null } }),
  );
  await page.goto("/groups");
  await expect(
    page.getByRole("heading", { name: "Your Groups" }),
  ).toBeFocused();
  await expect(
    page.getByRole("link", { name: "Groups", exact: true }),
  ).toHaveAttribute("aria-current", "page");
  await expect(
    page.getByRole("combobox", { name: "Language · English" }),
  ).toBeVisible();
  await expect(page.getByRole("combobox", { name: /Theme ·/ })).toBeVisible();
});
