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
} from "./support/groupMocks.js";

const limits = {
  groupBudgetVnd: 4000000,
  myCapVnd: null,
  effectiveCapVnd: 600000,
};

for (const [locale, theme, region, members] of [
  ["vi", "light", "Giới hạn chi tiêu", "Thành viên"],
  ["en", "dark", "Spending limits", "Members"],
] as const) {
  test(`the limits card sits beside Members and passes axe in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedInMember(page);
    await mockGroupDetails(page, () => groupDetails(limits));
    await mockTripParticipants(page);
    await page.goto(`/groups/${groupId}`);
    const card = page.getByRole("region", { name: region });
    const membersCard = page
      .getByRole("heading", { level: 2, name: members })
      .locator("..");
    await expect(card).toBeVisible();
    await expect(
      card.getByRole("heading", { level: 2, name: region }),
    ).toBeVisible();
    for (const width of [899, 900, 1280]) {
      await page.setViewportSize({ width, height: 800 });
      const cardBox = await card.boundingBox();
      const membersBox = await membersCard.boundingBox();
      if (!cardBox || !membersBox) throw new Error("cards are not rendered");
      if (width < 900) {
        expect(cardBox.y).toBeGreaterThanOrEqual(
          membersBox.y + membersBox.height - 1,
        );
        expect(Math.abs(cardBox.x - membersBox.x)).toBeLessThan(2);
      } else {
        expect(cardBox.x).toBeGreaterThanOrEqual(
          membersBox.x + membersBox.width - 1,
        );
        expect(membersBox.width).toBeGreaterThan(cardBox.width);
      }
      await expectNoOverflow(page);
    }
    await expectNoSeriousViolations(page);
  });
}
