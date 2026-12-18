import { expect, type Locator, type Page } from "@playwright/test";

export async function openSavedScheduleDetail(
  page: Page,
  scheduleId: string,
): Promise<void> {
  await page.goto(`/schedules/${scheduleId}`);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
}

export async function openSharedEditorFromDetail(
  page: Page,
  scheduleId: string,
): Promise<void> {
  await openSavedScheduleDetail(page, scheduleId);
  const editLink = page.getByRole("link", {
    name: /Edit itinerary|Chỉnh sửa lịch trình/i,
  });
  await expect(editLink).toBeVisible();
  await editLink.click();
  await expect(page).toHaveURL(new RegExp(`/schedules/${scheduleId}/edit`));
}

export function sharedStopCard(
  page: Page,
  placeName: string | RegExp,
): Locator {
  return page
    .getByRole("listitem")
    .filter({ has: page.getByRole("heading", { name: placeName }) })
    .first();
}

export async function setSharedStopDuration(
  stopLocator: Locator,
  minutes: number,
): Promise<void> {
  const durationInput = stopLocator.getByLabel(/Duration|Thời lượng/i);
  await durationInput.fill(String(minutes));
  await durationInput.blur();
}

export async function triggerSharedCheckAndReview(page: Page): Promise<void> {
  const btn = page.getByRole("button", {
    name: /Check and review|Kiểm tra và xem lại/i,
  });
  await expect(btn).toBeEnabled();
  await btn.click();
}

export async function submitSharedUpdateFromReview(page: Page): Promise<void> {
  const dialog = page.getByRole("dialog");
  await expect(dialog).toBeVisible({ timeout: 10_000 });
  await dialog
    .getByRole("button", {
      name: /Update group itinerary|Cập nhật lịch trình nhóm/i,
    })
    .click();
}

export async function startFromLatestOnConflict(page: Page): Promise<void> {
  const btn = page.getByRole("button", {
    name: /Start from latest|Bắt đầu từ bản mới nhất/i,
  });
  await expect(btn).toBeVisible();
  await btn.click();
}
