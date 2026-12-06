import { expect, test } from "@playwright/test";
import { expectNoSeriousViolations } from "./support/browserChecks.js";

test("reconciles creation that finishes after closing and reopening the dialog", async ({
  page,
}) => {
  const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
  const details = {
    groupId: id,
    name: "Late group",
    isOrganizer: true,
    memberCount: 1,
    members: [
      {
        memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
        displayName: "Linh",
        isOrganizer: true,
        availableForTrips: true,
      },
    ],
    limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
  };
  let release = () => {};
  let started = () => {};
  const pending = new Promise<void>((resolve) => {
    release = resolve;
  });
  const requestStarted = new Promise<void>((resolve) => {
    started = resolve;
  });
  let created = false;
  let posts = 0;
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
        items: created
          ? [
              {
                groupId: id,
                name: "Late group",
                isOrganizer: true,
                memberCount: 1,
              },
            ]
          : [],
        nextCursor: null,
      },
    }),
  );
  await page.route("**/groups", async (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    posts++;
    started();
    await pending;
    created = true;
    return route.fulfill({ status: 201, json: details });
  });
  await page.goto("/groups");
  await page.getByRole("button", { name: "Tạo nhóm" }).click();
  let dialog = page.getByRole("dialog", { name: "Tạo nhóm" });
  await dialog.getByRole("textbox", { name: "Tên nhóm" }).fill("Late group");
  await dialog.getByRole("button", { name: "Tạo nhóm" }).click();
  await requestStarted;
  await dialog.getByRole("button", { name: "Hủy" }).click();
  await page.getByRole("button", { name: "Tạo nhóm" }).click();
  dialog = page.getByRole("dialog", { name: "Tạo nhóm" });
  release();
  await expect(dialog.locator("p", { hasText: "Đã tạo nhóm." })).toBeVisible();
  await expect(page.getByTestId("group-announcer")).toHaveText("Đã tạo nhóm.");
  await dialog.getByRole("button", { name: "Hủy" }).click();
  await expect(page.getByRole("link", { name: "Late group" })).toBeVisible();
  await expect(page).toHaveURL(/\/groups$/);
  expect(posts).toBe(1);
});

test("an organizer renames a group with the keyboard", async ({ page }) => {
  const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
  let name = "Hà Nội";
  const details = () => ({
    groupId: id,
    name,
    isOrganizer: true,
    memberCount: 1,
    members: [
      {
        memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
        displayName: "Linh",
        isOrganizer: true,
        availableForTrips: true,
      },
    ],
    limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
  });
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
        items: [{ groupId: id, name, isOrganizer: true, memberCount: 1 }],
        nextCursor: null,
      },
    }),
  );
  await page.route(`**/groups/${id}/trip-participants`, (route) =>
    route.fulfill({
      json: {
        eligibleParticipants: [],
        unavailableMembers: [],
        limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
      },
    }),
  );
  await page.route(`**/groups/${id}`, (route) => {
    if (route.request().resourceType() === "document") return route.fallback();
    if (route.request().method() === "PATCH") {
      expect(route.request().postDataJSON()).toEqual({ name: "Đà Lạt" });
      name = "Đà Lạt";
    }
    return route.fulfill({ json: details() });
  });
  await page.goto(`/groups/${id}`);
  const rename = page.getByRole("button", { name: "Đổi tên" });
  await rename.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Đổi tên" });
  const input = dialog.getByRole("textbox", { name: "Tên nhóm" });
  await expect(input).toHaveValue("Hà Nội");
  await input.fill("  Đà Lạt  ");
  await expectNoSeriousViolations(page);
  await dialog.getByRole("button", { name: "Lưu" }).focus();
  await page.keyboard.press("Enter");
  await expect(rename).toBeFocused();
  await expect(page.getByRole("heading", { name: "Đà Lạt" })).toBeVisible();
  await expect(page.getByTestId("group-announcer")).toHaveText(
    "Đã đổi tên nhóm.",
  );
  await expect(
    page.locator("main p", { hasText: "Đã đổi tên nhóm." }),
  ).toBeVisible();
  await expect(page).toHaveTitle("Đà Lạt · TripMind");
  await page.getByRole("link", { name: "Nhóm của bạn" }).click();
  await expect(page.getByRole("link", { name: "Đà Lạt" })).toBeVisible();
});

test("creating a group opens the returned group and announces success", async ({
  page,
}) => {
  const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
  const detail = {
    groupId: id,
    name: "Hà Nội",
    isOrganizer: true,
    memberCount: 1,
    members: [
      {
        memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
        displayName: "Linh",
        isOrganizer: true,
        availableForTrips: true,
      },
    ],
    limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
  };
  let posts = 0;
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
  await page.route("**/groups", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    posts++;
    expect(route.request().postDataJSON()).toEqual({ name: "Hà Nội" });
    return route.fulfill({ status: 201, json: detail });
  });
  await page.route(`**/groups/${id}`, (route) =>
    route.fulfill({ json: detail }),
  );
  await page.goto("/groups");
  await page.getByRole("button", { name: "Tạo nhóm" }).click();
  const dialog = page.getByRole("dialog", { name: "Tạo nhóm" });
  await dialog.getByRole("textbox", { name: "Tên nhóm" }).fill("  Hà Nội  ");
  await dialog.getByRole("button", { name: "Tạo nhóm" }).click();
  await expect(page).toHaveURL(new RegExp(`/groups/${id}$`));
  await expect(page.getByRole("heading", { name: "Hà Nội" })).toBeFocused();
  await expect(page.getByTestId("group-announcer")).toHaveText("Đã tạo nhóm.");
  await expect(
    page.locator("main p", { hasText: "Đã tạo nhóm." }),
  ).toBeVisible();
  expect(posts).toBe(1);
});

test("the create dialog contains focus and returns it on escape", async ({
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
    route.fulfill({ json: { items: [], nextCursor: null } }),
  );
  await page.setViewportSize({ width: 390, height: 350 });
  await page.goto("/groups");
  const trigger = page.getByRole("button", { name: "Tạo nhóm" });
  await trigger.focus();
  await page.keyboard.press("Enter");
  const dialog = page.getByRole("dialog", { name: "Tạo nhóm" });
  await expect(dialog.getByRole("textbox", { name: "Tên nhóm" })).toBeFocused();
  await expectNoSeriousViolations(page);
  await page.keyboard.press("Shift+Tab");
  await expect(dialog.getByRole("button", { name: "Đóng" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();
  await expect(trigger).toBeFocused();
});

test("announces and focuses newly loaded groups", async ({ page }) => {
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
  await page.route("**/groups?*", (route) => {
    const next = new URL(route.request().url()).searchParams.has("cursor");
    return route.fulfill({
      json: next
        ? {
            items: [
              {
                groupId: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
                name: "Second",
                isOrganizer: false,
                memberCount: 1,
              },
            ],
            nextCursor: null,
          }
        : {
            items: [
              {
                groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
                name: "First",
                isOrganizer: true,
                memberCount: 1,
              },
            ],
            nextCursor: "a+b/= ?",
          },
    });
  });
  await page.goto("/groups");
  const more = page.getByRole("button", { name: "Xem thêm" });
  await more.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("link", { name: "Second" })).toBeFocused();
  await expect(page.locator('[aria-live="polite"]')).toContainText(
    "Đã tải thêm 1 nhóm.",
  );
  await expect(
    page.getByText("Đã hiển thị tất cả nhóm của bạn."),
  ).toBeVisible();
  const language = page.getByRole("combobox", {
    name: "Ngôn ngữ · Tiếng Việt",
  });
  await language.click();
  await page.getByRole("option", { name: "English" }).click();
  await expect(
    page.getByRole("combobox", { name: "Language · English" }),
  ).toBeFocused();
  await expect(page.locator('[aria-live="polite"]')).toHaveText(
    "Đã tải thêm 1 nhóm.",
  );
});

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
          {
            groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
            name: "Hà Nội",
            isOrganizer: true,
            memberCount: 2,
          },
        ],
        nextCursor: null,
      },
    }),
  );
  await page.route("**/groups/0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51", (route) =>
    route.fulfill({
      json: {
        groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
        name: "Hà Nội",
        isOrganizer: true,
        memberCount: 1,
        members: [
          {
            memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
            displayName: "Linh",
            isOrganizer: true,
            availableForTrips: true,
          },
        ],
        limits: { groupBudgetVnd: null, myCapVnd: null, effectiveCapVnd: null },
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
  expect(
    await card.evaluate((element) => getComputedStyle(element).outlineStyle),
  ).toBe("none");
  expect(
    await card.evaluate(
      (element) => getComputedStyle(element, "::before").outlineWidth,
    ),
  ).toBe("3px");
  await expect(
    page.getByRole("combobox", { name: "Ngôn ngữ · Tiếng Việt" }),
  ).toBeVisible();
  await expect(
    page.getByRole("combobox", { name: /Giao diện ·/ }),
  ).toBeVisible();
  await expectNoSeriousViolations(page);
  for (const width of [320, 390, 480, 768, 1199, 1280]) {
    await page.setViewportSize({ width, height: 800 });
    const brandWidth = await page
      .getByRole("link", { name: "TripMind" })
      .locator("span")
      .evaluate((element) => element.getBoundingClientRect().width);
    expect(brandWidth).toBe(width < 480 ? 32 : 155);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    if ([390, 480, 1280].includes(width)) {
      const linkBox = await groups.boundingBox();
      const preferenceBox = await page
        .getByRole("combobox", { name: "Ngôn ngữ · Tiếng Việt" })
        .boundingBox();
      expect(linkBox?.y).toBe(preferenceBox?.y);
    }
  }
  await card.focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Hà Nội" })).toBeFocused();
  await expect(page.getByRole("heading", { name: "Thành viên" })).toBeVisible();
  await expectNoSeriousViolations(page);
  for (const width of [899, 900]) {
    await page.setViewportSize({ width, height: 800 });
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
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
  for (const width of [390, 480, 768, 1199, 1280]) {
    await page.setViewportSize({ width, height: 800 });
    const brandWidth = await page
      .getByRole("link", { name: "TripMind" })
      .locator("span")
      .evaluate((element) => element.getBoundingClientRect().width);
    expect(brandWidth).toBe(width < 480 ? 32 : 155);
    expect(
      await page.evaluate(
        () => document.documentElement.scrollWidth <= window.innerWidth,
      ),
    ).toBe(true);
    if ([390, 480, 1280].includes(width)) {
      const linkBox = await page
        .getByRole("link", { name: "Groups", exact: true })
        .boundingBox();
      const preferenceBox = await page
        .getByRole("combobox", { name: "Language · English" })
        .boundingBox();
      expect(linkBox?.y).toBe(preferenceBox?.y);
    }
  }
});
