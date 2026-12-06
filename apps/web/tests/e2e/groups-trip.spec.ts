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
  mockSignedInMember,
  mockTripParticipants,
  tripParticipants,
} from "./support/groupMocks.js";

const limits = {
  groupBudgetVnd: 3000000,
  myCapVnd: null,
  effectiveCapVnd: 800000,
};

for (const [locale, theme, trip, members, unavailable] of [
  ["vi", "light", "Chuyến đi nhóm", "Thành viên", "Không khả dụng"],
  ["en", "dark", "Group trip", "Members", "Unavailable"],
] as const) {
  test(`the group trip card sits above Members and passes axe in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedInMember(page);
    await mockGroupDetails(page, () => groupDetails(limits));
    await mockTripParticipants(page, () =>
      tripParticipants({ unavailable: true, limits }),
    );
    await page.goto(`/groups/${groupId}`);
    const card = page.getByRole("region", { name: trip });
    const membersCard = page
      .getByRole("heading", { level: 2, name: members })
      .locator("..");
    await expect(card.getByText(unavailable, { exact: true })).toBeVisible();
    await expect(card.getByRole("checkbox")).toHaveCount(0);
    for (const width of [899, 900, 1280]) {
      await page.setViewportSize({ width, height: 800 });
      const cardBox = await card.boundingBox();
      const membersBox = await membersCard.boundingBox();
      if (!cardBox || !membersBox) throw new Error("cards are not rendered");
      expect(cardBox.y + cardBox.height).toBeLessThanOrEqual(membersBox.y + 1);
      expect(Math.abs(cardBox.x - membersBox.x)).toBeLessThan(2);
      await expectNoOverflow(page);
    }
    await expectNoSeriousViolations(page);
  });
}

test("a failed read keeps the page and offers Try again in the card", async ({
  page,
}) => {
  await setPreferences(page, "en", "light");
  await mockSignedInMember(page);
  await mockGroupDetails(page, () => groupDetails(limits));
  let failing = true;
  await page.route(`**/groups/${groupId}/trip-participants`, (route) =>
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
      : route.fulfill({ json: tripParticipants({ limits }) }),
  );
  await page.goto(`/groups/${groupId}`);
  const card = page.getByRole("region", { name: "Group trip" });
  await expect(
    card.getByText("Could not load trip participants."),
  ).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Spending limits" }),
  ).toBeVisible();
  await expectNoSeriousViolations(page);
  failing = false;
  await card.getByRole("button", { name: "Try again" }).click();
  await expect(card.getByText("Selected by default").first()).toBeVisible();
});
