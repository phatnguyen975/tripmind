import { expect, type Locator, type Page } from "@playwright/test";
import { controlRequest, type ControlResponse } from "./travelGroups.js";

export interface BackdatedSchedule {
  scheduleId: string;
  startDate: string;
  endDate: string;
}

/**
 * Moves a saved schedule's trip dates so that its last one falls that many
 * days before the backend's current date.
 */
export async function backdateSchedule(
  scheduleId: string,
  days: number,
): Promise<ControlResponse<BackdatedSchedule>> {
  return controlRequest("/stop-feedback/schedules/backdate", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ scheduleId, days }),
  });
}

/** Deletes one account's membership of a group; no product operation does. */
export async function removeGroupMember(
  groupId: string,
  email: string,
): Promise<ControlResponse<never>> {
  return controlRequest("/groups/remove-member", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ groupId, email }),
  });
}

export type ReportReason = "closed" | "wrong_price" | "too_far" | "poor_fit";

// The pages are matched in both languages, so a journey may run in either.
const REASON_LABELS: Record<ReportReason, RegExp> = {
  closed: /^(Đã đóng cửa|Closed)$/,
  wrong_price: /^(Sai giá|Wrong price)$/,
  too_far: /^(Quá xa|Too far away)$/,
  poor_fit: /^(Không phù hợp|Poor fit)$/,
};

/**
 * Opens the report dialog of the stop at the place, on the saved schedule that
 * the page shows. The name is the one shown in the page's language.
 */
export async function openReportDialog(
  page: Page,
  placeName: string,
): Promise<Locator> {
  const place = placeName.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  await page
    .getByRole("button", { name: new RegExp(`^(Báo cáo|Report) ${place}$`) })
    .click();
  const dialog = page.getByRole("dialog", {
    name: new RegExp(`^(Báo cáo điểm dừng|Report scheduled stop): ${place}$`),
  });
  await expect(dialog).toBeVisible();
  return dialog;
}

/** Reports the stop through its dialog and waits for the confirmation. */
export async function reportStop(
  page: Page,
  { placeName, reason }: { placeName: string; reason: ReportReason },
): Promise<void> {
  const dialog = await openReportDialog(page, placeName);
  await dialog.getByRole("radio", { name: REASON_LABELS[reason] }).check();
  await dialog
    .getByRole("button", { name: /^(Gửi báo cáo|Submit report)$/ })
    .click();
  await expect(dialog).toBeHidden();
  await expect(
    page
      .getByText(/Đã ghi nhận báo cáo điểm dừng\.|Stop report recorded\./)
      .first(),
  ).toBeVisible();
}

// The openers below wait only for the page heading, so a journey can also open
// a page that denies the visitor.
async function openPage(page: Page, path: string): Promise<void> {
  await page.goto(path);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
}

export async function openMyStopReports(page: Page): Promise<void> {
  await openPage(page, "/stop-reports");
}

/** Opens a saved schedule and returns its section of stop reports. */
export async function openScheduleReports(
  page: Page,
  scheduleId: string,
): Promise<Locator> {
  await openPage(page, `/schedules/${scheduleId}`);
  return page.getByRole("region", {
    name: /^(Báo cáo trên lịch trình này|Reports on this schedule)$/,
  });
}

/** Opens the administrator queue with the filters its address can carry. */
export async function openAdminStopReports(
  page: Page,
  filters: Partial<
    Record<"reason" | "mode" | "scheduleId" | "runId", string>
  > = {},
): Promise<void> {
  const query = new URLSearchParams(filters).toString();
  await openPage(page, `/admin/stop-reports${query ? `?${query}` : ""}`);
}

export async function openAdminStopReport(
  page: Page,
  reportId: string,
): Promise<void> {
  await openPage(page, `/admin/stop-reports/${reportId}`);
}
