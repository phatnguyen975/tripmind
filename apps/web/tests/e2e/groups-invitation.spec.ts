import { expect, test } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import {
  groupDetails,
  groupId,
  mockGroupDetails,
  mockInvitationStatus,
  mockSignedInMember,
  mockTripParticipants,
} from "./support/groupMocks.js";

const limits = {
  groupBudgetVnd: 4000000,
  myCapVnd: null,
  effectiveCapVnd: 600000,
};
const live = { live: true, expiresAt: "2026-12-13T02:00:00Z" };

for (const [locale, theme, region, limitsName, members, status] of [
  [
    "vi",
    "light",
    "Link mời",
    "Giới hạn chi tiêu",
    "Thành viên",
    "Link đang hoạt động, hết hạn 09:00 13 thg 12, 2026.",
  ],
  [
    "en",
    "dark",
    "Invitation link",
    "Spending limits",
    "Members",
    "A link is live and expires Dec 13, 2026, 9:00 AM.",
  ],
] as const) {
  test(`the invitation link card sits below Spending limits and passes axe in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedInMember(page);
    await mockGroupDetails(page, () => groupDetails(limits));
    await mockTripParticipants(page);
    await mockInvitationStatus(page, () => live);
    await page.goto(`/groups/${groupId}`);
    const card = page.getByRole("region", { name: region });
    const limitsCard = page.getByRole("region", { name: limitsName });
    const membersCard = page
      .getByRole("heading", { level: 2, name: members })
      .locator("..");
    await expect(card.getByText(status)).toBeVisible();
    await expect(
      card.getByRole("heading", { level: 2, name: region }),
    ).toBeVisible();
    for (const width of [320, 899, 900, 1280]) {
      await page.setViewportSize({ width, height: 800 });
      const cardBox = await card.boundingBox();
      const limitsBox = await limitsCard.boundingBox();
      const membersBox = await membersCard.boundingBox();
      if (!cardBox || !limitsBox || !membersBox)
        throw new Error("cards are not rendered");
      expect(cardBox.y).toBeGreaterThanOrEqual(
        limitsBox.y + limitsBox.height - 1,
      );
      expect(Math.abs(cardBox.x - limitsBox.x)).toBeLessThan(2);
      if (width < 900) {
        expect(limitsBox.y).toBeGreaterThanOrEqual(
          membersBox.y + membersBox.height - 1,
        );
      } else {
        expect(cardBox.x).toBeGreaterThanOrEqual(
          membersBox.x + membersBox.width - 1,
        );
      }
      await expectNoOverflow(page);
    }
    await expectNoSeriousViolations(page);
  });
}

test("a member who is not the organizer sees no card and sends no invitation request", async ({
  page,
}) => {
  await setPreferences(page, "en", "light");
  await mockSignedInMember(page);
  await mockGroupDetails(page, () => groupDetails(limits, false));
  await mockTripParticipants(page);
  const requests: string[] = [];
  page.on("request", (request) => {
    if (request.url().includes("/invitation")) requests.push(request.url());
  });
  await page.goto(`/groups/${groupId}`);
  await expect(
    page.getByRole("region", { name: "Spending limits" }),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Invitation link" }),
  ).toHaveCount(0);
  expect(requests).toEqual([]);
});

test("a failed read keeps the page and offers Try again in the card", async ({
  page,
}) => {
  await setPreferences(page, "en", "light");
  await mockSignedInMember(page);
  await mockGroupDetails(page, () => groupDetails(limits));
  await mockTripParticipants(page);
  let failing = true;
  await page.route(`**/groups/${groupId}/invitation`, (route) =>
    failing
      ? route.fulfill({
          status: 500,
          json: {
            type: "urn:tripmind:problem:internal-error",
            title: "Error",
            status: 500,
            detail: "Error",
          },
        })
      : route.fulfill({ json: live }),
  );
  await page.goto(`/groups/${groupId}`);
  const card = page.getByRole("region", { name: "Invitation link" });
  await expect(
    card.getByText("Could not load the invitation link."),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Spending limits" }),
  ).toBeVisible();
  await expectNoSeriousViolations(page);
  failing = false;
  await card.getByRole("button", { name: "Try again" }).click();
  await expect(card.getByText(/^A link is live and expires/)).toBeVisible();
});

const token = "example-invitation-token-000000000000000000";

for (const [locale, theme, text] of [
  [
    "vi",
    "light",
    {
      create: "Tạo link mời",
      replace: "Tạo link mới",
      submit: "Tạo link",
      copy: "Sao chép link",
      done: "Xong",
      expiry: "Thời hạn",
      warning: "Link hiện tại sẽ ngừng hoạt động ngay khi link mới được tạo.",
      ready: "Link mời đã sẵn sàng",
      linkLabel: "Link mời",
    },
  ],
  [
    "en",
    "dark",
    {
      create: "Create invitation link",
      replace: "Create a new link",
      submit: "Create link",
      copy: "Copy link",
      done: "Done",
      expiry: "Expires after",
      warning:
        "The current link stops working as soon as the new one is created.",
      ready: "Your invitation link is ready",
      linkLabel: "Invitation link",
    },
  ],
] as const) {
  test(`the issue dialog works with the keyboard, reflows and passes axe in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedInMember(page);
    await mockGroupDetails(page, () => groupDetails(limits));
    await mockTripParticipants(page);
    await mockInvitationStatus(page, () => live);
    const issued: unknown[] = [];
    await page.route(`**/groups/${groupId}/invitation`, (route) => {
      const request = route.request();
      if (request.method() === "POST") {
        issued.push(request.postDataJSON());
        return route.fulfill({
          status: 201,
          json: { token, expiresAt: "2026-12-13T02:00:00Z" },
        });
      }
      return route.fulfill({ json: live });
    });
    await page.goto(`/groups/${groupId}`);
    const trigger = page.getByRole("button", { name: text.replace });
    await trigger.focus();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog");
    await expect(dialog.getByText(text.warning)).toBeVisible();
    await expect(
      dialog.getByRole("radiogroup", { name: text.expiry }).getByRole("radio", {
        checked: true,
      }),
    ).toBeFocused();
    await expectNoSeriousViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();

    await page.setViewportSize({ width: 320, height: 568 });
    await page.addStyleTag({ content: "html { font-size: 200%; }" });
    await page.keyboard.press("Enter");
    await dialog
      .getByRole("button", { name: text.submit })
      .scrollIntoViewIfNeeded();
    await dialog.getByRole("button", { name: text.submit }).click();
    await expect(
      dialog.getByRole("heading", { name: text.ready }),
    ).toBeVisible();
    expect(issued).toEqual([{ expiresInDays: 7 }]);
    const field = dialog.getByRole("textbox", { name: text.linkLabel });
    await expect(field).toHaveValue(new RegExp(`/join#${token}$`));
    for (const name of [text.copy, text.done]) {
      const control = dialog.getByRole("button", { name });
      await control.scrollIntoViewIfNeeded();
      await expect(control).toBeInViewport();
    }
    await expectNoOverflow(page);
    await expectNoSeriousViolations(page);
    await dialog.getByRole("button", { name: text.done }).click();
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();
    await expect(page.locator("body")).not.toContainText(token);
    expect(page.url()).not.toContain(token);
  });
}

for (const [locale, theme, text] of [
  [
    "vi",
    "light",
    {
      region: "Link mời",
      revoke: "Thu hồi link",
      cancel: "Hủy",
      confirm: "Thu hồi",
      title: "Thu hồi link mời?",
      none: "Nhóm chưa có link mời đang hoạt động.",
      revoked: "Đã thu hồi link mời.",
    },
  ],
  [
    "en",
    "dark",
    {
      region: "Invitation link",
      revoke: "Revoke link",
      cancel: "Cancel",
      confirm: "Revoke",
      title: "Revoke the invitation link?",
      none: "The group has no live invitation link.",
      revoked: "Revoked the invitation link.",
    },
  ],
] as const) {
  test(`the revoke dialog works with the keyboard and passes axe in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedInMember(page);
    await mockGroupDetails(page, () => groupDetails(limits));
    await mockTripParticipants(page);
    let isLive = true;
    const deletes: (string | null)[] = [];
    await page.route(`**/groups/${groupId}/invitation`, (route) => {
      const request = route.request();
      if (request.method() === "DELETE") {
        deletes.push(request.postData());
        isLive = false;
        return route.fulfill({ status: 204 });
      }
      return route.fulfill({
        json: isLive ? live : { live: false, expiresAt: null },
      });
    });
    await page.goto(`/groups/${groupId}`);
    const trigger = page.getByRole("button", { name: text.revoke });
    await trigger.focus();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog");
    await expect(
      dialog.getByRole("heading", { name: text.title }),
    ).toBeVisible();
    await expect(
      dialog.getByRole("button", { name: text.cancel }),
    ).toBeFocused();
    await expectNoSeriousViolations(page);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();
    expect(deletes).toEqual([]);

    await page.keyboard.press("Enter");
    await dialog.getByRole("button", { name: text.confirm }).click();
    await expect(dialog).toBeHidden();
    const card = page.getByRole("region", { name: text.region });
    await expect(card.getByText(text.none)).toBeVisible();
    await expect(
      card.getByRole("heading", { level: 2, name: text.region }),
    ).toBeFocused();
    await expect(trigger).toHaveCount(0);
    await expect(page.getByText(text.revoked).first()).toBeVisible();
    expect(deletes).toEqual([null]);
    // The issue control changes from secondary to primary; axe must not
    // sample its colors mid-transition.
    await page.evaluate(() =>
      Promise.all(
        document.getAnimations().map((animation) => animation.finished),
      ),
    );
    await expectNoSeriousViolations(page);
  });
}
