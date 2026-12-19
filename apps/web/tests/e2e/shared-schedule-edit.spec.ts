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
import { mockStopReports } from "./support/stopReportMocks.js";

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
    await mockStopReports(page);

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
    await mockStopReports(page);

    await page.goto(`/schedules/${detailId}/edit`);
    await expect(
      page.getByText(
        "The first trip date has passed, so this schedule is read-only.",
      ),
    ).toBeVisible();
    await expectNoOverflow(page);
    await expectNoSeriousViolations(page);
  });

  test("evaluates, reviews, and updates a shared itinerary on desktop", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 1280, height: 800 });
    await mockPlanner(page);
    const base = {
      ...overBudgetDetail(),
      revision: 4,
      mode: "manual",
      sharedEdit: { revision: 4, state: "editable" },
    };
    await mockSchedule(page, base);
    await mockStopReports(page);

    await page.route(`**/schedules/${detailId}/evaluation`, async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          revision: 4,
          evaluatedAt: "2026-12-15T03:00:00Z",
          release: { version: "hcm-r1" },
          currentGroupBudgetVnd: 200000,
          participants: [],
          stops: [],
          totalVnd: 50000,
          violations: [],
          warnings: [
            {
              code: "holidayUnverified",
              message: "Giờ lễ chưa xác minh",
              date: "2026-12-12",
              civilDate: null,
              stopId: null,
            },
          ],
          reviewDigest: "r1.valid",
        }),
      });
    });

    await page.route(`**/schedules/${detailId}`, async (route) => {
      if (route.request().method() === "PATCH") {
        await route.fulfill({
          status: 200,
          contentType: "application/json",
          body: JSON.stringify({
            ...base,
            revision: 5,
            sharedEdit: { revision: 5, state: "editable" },
          }),
        });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/schedules/${detailId}/edit`);
    await page.getByRole("button", { name: "Kiểm tra và xem lại" }).click();

    const dialog = page.getByRole("dialog", { name: "Xem lại thay đổi" });
    await expect(dialog).toBeVisible();
    await expectNoSeriousViolations(page);

    await dialog
      .getByRole("button", { name: "Cập nhật lịch trình nhóm" })
      .click();
    await expect(page).toHaveURL(`/schedules/${detailId}`);
    await expect(page.getByText("Đã cập nhật lịch trình nhóm.")).toBeVisible();
  });

  test("recovers from 409 revision-stale on a short mobile viewport", async ({
    page,
  }) => {
    await page.setViewportSize({ width: 390, height: 560 });
    await setPreferences(page, "en", "dark");
    await mockPlanner(page);
    const base = {
      ...overBudgetDetail(),
      revision: 4,
      mode: "manual",
      sharedEdit: { revision: 4, state: "editable" },
    };
    await mockSchedule(page, base);
    await mockStopReports(page);

    await page.route(`**/schedules/${detailId}/evaluation`, async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          revision: 4,
          evaluatedAt: "2026-12-15T03:00:00Z",
          release: { version: "hcm-r1" },
          currentGroupBudgetVnd: 200000,
          participants: [],
          stops: [],
          totalVnd: 50000,
          violations: [],
          warnings: [],
          reviewDigest: "r1.valid",
        }),
      });
    });

    await page.route(`**/schedules/${detailId}`, async (route) => {
      if (route.request().method() === "PATCH") {
        await route.fulfill({
          status: 409,
          contentType: "application/problem+json",
          body: JSON.stringify({
            type: "urn:tripmind:problem:shared-schedule-revision-stale",
            title: "This itinerary changed",
            status: 409,
            detail: "Open the latest itinerary.",
          }),
        });
        return;
      }
      await route.fallback();
    });

    await page.goto(`/schedules/${detailId}/edit`);
    await page.getByRole("button", { name: "Check and review" }).click();
    const dialog = page.getByRole("dialog", { name: "Review changes" });
    await dialog
      .getByRole("button", { name: "Update group itinerary" })
      .click();

    await expect(
      page.getByRole("heading", { name: "This itinerary changed" }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Latest saved itinerary" }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Your attempted changes" }),
    ).toBeVisible();
    await expectNoOverflow(page);
    await expectNoSeriousViolations(page);
  });
});
