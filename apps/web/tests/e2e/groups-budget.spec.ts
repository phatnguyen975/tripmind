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
  type Limits,
} from "./support/groupMocks.js";

for (const [locale, theme, copy] of [
  [
    "vi",
    "light",
    {
      set: "Đặt ngân sách",
      change: "Đổi ngân sách",
      amount: "Số tiền (₫)",
      save: "Lưu",
      cancel: "Hủy",
    },
  ],
  [
    "en",
    "dark",
    {
      set: "Set budget",
      change: "Change budget",
      amount: "Amount (₫)",
      save: "Save",
      cancel: "Cancel",
    },
  ],
] as const) {
  test(`the budget dialog works with the keyboard and passes axe in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedInMember(page);
    let limits: Limits = {
      groupBudgetVnd: null,
      myCapVnd: null,
      effectiveCapVnd: null,
    };
    const patches: unknown[] = [];
    await mockGroupDetails(
      page,
      () => groupDetails(limits),
      (method, body) => {
        if (method === "PATCH") {
          patches.push(body);
          limits = {
            ...limits,
            groupBudgetVnd: (body as { groupBudgetVnd: number }).groupBudgetVnd,
          };
        }
      },
    );
    await mockTripParticipants(page, () => tripParticipants({ limits }));
    await page.goto(`/groups/${groupId}`);

    const trigger = page.getByRole("button", { name: copy.set });
    await trigger.focus();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: copy.set });
    const field = dialog.getByRole("textbox", { name: copy.amount });
    await expect(field).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(trigger).toBeFocused();

    await page.keyboard.press("Enter");
    await field.fill("999");
    await dialog.getByRole("button", { name: copy.save }).click();
    await expect(field).toHaveAttribute("aria-invalid", "true");
    await expectNoSeriousViolations(page);

    await page.setViewportSize({ width: 320, height: 600 });
    await page.addStyleTag({ content: "html { font-size: 200%; }" });
    await expectNoOverflow(page);
    const save = dialog.getByRole("button", { name: copy.save });
    const cancel = dialog.getByRole("button", { name: copy.cancel });
    await save.scrollIntoViewIfNeeded();
    await expect(save).toBeInViewport();
    await cancel.scrollIntoViewIfNeeded();
    await expect(cancel).toBeInViewport();

    await field.fill("4.000.000");
    await save.scrollIntoViewIfNeeded();
    await save.click();
    await expect(dialog).toBeHidden();
    expect(patches).toEqual([{ groupBudgetVnd: 4000000 }]);
    await expect(page.getByRole("button", { name: copy.change })).toBeFocused();
  });
}
