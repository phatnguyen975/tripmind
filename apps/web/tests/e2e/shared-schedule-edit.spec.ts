import { expect, test } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import { mockPlanner } from "./support/planMocks.js";
import {
  detailId,
  mockSchedule,
  overBudgetDetail,
} from "./support/scheduleMocks.js";

test.describe("Shared schedule editor", () => {
  test("opens from saved detail, edits stops locally, and confirms before leaving", async ({
    page,
  }) => {
    await mockPlanner(page);
    await mockSchedule(page, {
      ...overBudgetDetail(),
      revision: 4,
      mode: "manual",
      sharedEdit: { revision: 4, state: "editable" },
    });

    await page.goto(`/schedules/${detailId}`);
    const editLink = page.getByRole("link", { name: "Chỉnh sửa lịch trình" });
    await expect(editLink).toBeVisible();
    await editLink.click();

    await expect(page).toHaveURL(`/schedules/${detailId}/edit`);
    await expect(page.getByText("Nhóm Saigon Weekend")).toBeVisible();

    await expectNoOverflow(page);
    await expectNoSeriousViolations(page);

    // Edit: remove a stop and trigger leave confirmation
    await page.getByRole("button", { name: "Xóa điểm dừng" }).first().click();
    await page.getByRole("link", { name: "Quay lại lịch trình" }).click();

    const alertDialog = page.getByRole("alertdialog");
    await expect(alertDialog).toBeVisible();
    await alertDialog.getByRole("button", { name: "Ở lại" }).click();
    await expect(alertDialog).toBeHidden();

    // Leave and discard
    await page.getByRole("link", { name: "Quay lại lịch trình" }).click();
    await page.getByRole("button", { name: "Rời đi và hủy thay đổi" }).click();
    await expect(page).toHaveURL(`/schedules/${detailId}`);
  });

  test("renders read-only in English dark mode on mobile when tripDatePast", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 320, height: 640 });
    await setPreferences(page, "en", "dark");
    await mockPlanner(page);
    await mockSchedule(page, {
      ...overBudgetDetail(),
      revision: 2,
      mode: "manual",
      sharedEdit: { revision: 2, state: "tripDatePast" },
    });

    await page.goto(`/schedules/${detailId}/edit`);
    await expect(
      page.getByText(
        "The first trip date has passed, so this schedule is read-only.",
      ),
    ).toBeVisible();
    await expectNoOverflow(page);
    await expectNoSeriousViolations(page);
  });
});
