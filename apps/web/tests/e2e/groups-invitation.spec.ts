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
