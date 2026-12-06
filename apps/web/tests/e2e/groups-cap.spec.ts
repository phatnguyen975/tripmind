import { expect, test } from "@playwright/test";
import {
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
  type Limits,
} from "./support/groupMocks.js";

for (const [locale, theme, copy] of [
  [
    "vi",
    "light",
    {
      set: "Đặt giới hạn",
      change: "Đổi giới hạn",
      remove: "Xóa giới hạn của tôi",
      amount: "Số tiền (₫)",
      save: "Lưu",
    },
  ],
  [
    "en",
    "dark",
    {
      set: "Set cap",
      change: "Change cap",
      remove: "Remove my cap",
      amount: "Amount (₫)",
      save: "Save",
    },
  ],
] as const) {
  test(`a member sets, changes and removes their cap with the keyboard in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedInMember(page);
    let limits: Limits = {
      groupBudgetVnd: 2000000,
      myCapVnd: null,
      effectiveCapVnd: 600000,
    };
    const puts: unknown[] = [];
    await mockGroupDetails(page, () => groupDetails(limits, false));
    await mockTripParticipants(page, () => tripParticipants({ limits }));
    await page.route(`**/groups/${groupId}/my-cap`, (route) => {
      const body = route.request().postDataJSON() as {
        personalCapVnd: number | null;
      };
      puts.push(body);
      limits = {
        ...limits,
        myCapVnd: body.personalCapVnd,
        effectiveCapVnd:
          body.personalCapVnd === null
            ? 600000
            : Math.min(body.personalCapVnd, 600000),
      };
      return route.fulfill({ json: { limits } });
    });
    await page.goto(`/groups/${groupId}`);

    const dialog = page.getByRole("dialog");
    const field = dialog.getByRole("textbox", { name: copy.amount });
    let trigger = page.getByRole("button", { name: copy.set });
    await trigger.focus();
    await page.keyboard.press("Enter");
    await expect(field).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();

    await page.keyboard.press("Enter");
    await expect(field).toBeFocused();
    await page.keyboard.type("900000");
    await page.keyboard.press("Enter");
    await expect(dialog).toBeHidden();
    trigger = page.getByRole("button", { name: copy.change });
    await expect(trigger).toBeFocused();

    await page.keyboard.press("Enter");
    await expect(field).toBeFocused();
    await expect(
      dialog.getByRole("button", { name: copy.remove }),
    ).toBeVisible();
    await expectNoSeriousViolations(page);
    await page.keyboard.press("Tab");
    await page.keyboard.press("Tab");
    await expect(
      dialog.getByRole("button", { name: copy.remove }),
    ).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(dialog).toBeHidden();
    await expect(page.getByRole("button", { name: copy.set })).toBeFocused();
    expect(puts).toEqual([
      { personalCapVnd: 900000 },
      { personalCapVnd: null },
    ]);
  });
}
