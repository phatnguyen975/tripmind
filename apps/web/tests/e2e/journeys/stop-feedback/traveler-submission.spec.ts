import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  deactivateReleases,
  getPlanningReleaseState,
  getPlanningScheduleState,
  restoreHcmR1,
} from "../support/journeyHarness.js";
import { PLACES } from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  backdateSchedule,
  draftStopPlan,
  fileStopReport,
  listAdminReports,
  listScheduleReports,
  openMyStopReports,
  openReportDialog,
  openScheduleReports,
  reportActions,
  reportStop,
  saveStopSchedule,
  type ReportReason,
} from "../support/stopReports.js";
import {
  apiAccessToken,
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
  setAccountStatus,
  type SyntheticAccount,
} from "../support/travelGroups.js";

const STALE_MESSAGE =
  "Lịch trình vừa được cập nhật lên phiên bản mới hơn. Hãy tải lại phiên bản mới nhất trước khi báo cáo.";
const DUPLICATE_MESSAGE =
  "Bạn đã gửi báo cáo với lý do này cho điểm dừng trên phiên bản hiện tại.";

/** The token of a fresh administrator, who checks what was recorded. */
async function administrator(): Promise<string> {
  return apiAccessToken(await seedAccount("An Admin", "admin"));
}

/** A group with a budget, ready to plan for. */
async function group(organizer: SyntheticAccount, members: SyntheticAccount[]) {
  const prepared = await prepareGroup("Saigon Weekend", organizer, members);
  const token = (account: SyntheticAccount) =>
    prepared.tokens.get(account.accountId)!;
  const budget = await groupsApi(
    token(organizer),
    "PATCH",
    `/groups/${prepared.groupId}`,
    { groupBudgetVnd: 3_000_000 },
  );
  expect(budget.status).toBe(200);
  return { groupId: prepared.groupId, token };
}

async function readSchedule(token: string, scheduleId: string) {
  const read = await planningApi<{
    revision?: number;
    sharedEdit?: { revision: number };
    itinerary: Array<{ date: string; stops: Array<{ stopId: string }> }>;
  }>(token, "GET", `/schedules/${scheduleId}`);
  expect(read.status).toBe(200);
  return read.body;
}

/** Saves a shared update that replaces the schedule's one stop. */
async function replaceStop(
  token: string,
  scheduleId: string,
  visit: { placeId: string; startMinute: number; endMinute: number },
): Promise<void> {
  const { itinerary } = await readSchedule(token, scheduleId);
  const replaced = [
    {
      date: itinerary[0]!.date,
      stops: [{ stopId: randomUUID(), ...visit, selections: [] }],
    },
  ];
  const review = await planningApi<{ reviewDigest?: string }>(
    token,
    "POST",
    `/schedules/${scheduleId}/evaluation`,
    { revision: 1, itinerary: replaced },
  );
  expect(review.status).toBe(200);
  expect(review.body.reviewDigest).toBeTruthy();
  const saved = await planningApi(token, "PATCH", `/schedules/${scheduleId}`, {
    revision: 1,
    itinerary: replaced,
    reviewDigest: review.body.reviewDigest,
  });
  expect(saved.status).toBe(200);
}

/** The listed price and weekly hours of a fresh load of the place's page. */
async function readPlaceFacts(page: Page, placeId: string) {
  await page.goto(`/places/${placeId}`);
  const prices = page.getByRole("region", { name: "Giá", exact: true });
  const hours = page.getByRole("region", { name: "Giờ mở cửa" });
  await expect(prices).toBeVisible();
  return {
    listedPrice: await prices.getByRole("definition").innerText(),
    hours: await hours.getByRole("row").allInnerTexts(),
  };
}

async function expectNoRunEvidence(page: Page): Promise<void> {
  await expect(page.getByRole("main")).not.toContainText(
    /Run ID|runId|Bằng chứng chạy|Agent Run/i,
  );
}

test.describe("Traveler stop report submission (FEAT-011-T05.3)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await restoreHcmR1().catch(() => undefined);
    await sessions.closeAll();
  });

  test("T05.3-AC-1: the creator reports a stop on an individual schedule and sees it again without run evidence", async () => {
    const adminToken = await administrator();
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const scheduleId = await saveStopSchedule(token, [tripDate(2)]);
    const { page } = await sessions.open(linh);
    const section = await openScheduleReports(page, scheduleId);
    await reportStop(page, {
      placeName: PLACES.postOffice.name,
      reason: "closed",
    });

    await page.reload();
    await expect(section.getByRole("listitem")).toHaveCount(1);
    await expect(section.getByRole("listitem")).toContainText("Đã đóng cửa");
    await expect(section.getByRole("listitem")).toContainText(
      PLACES.postOffice.name,
    );
    await expectNoRunEvidence(page);

    await openMyStopReports(page);
    const mine = page
      .getByRole("listitem")
      .filter({ hasText: PLACES.postOffice.name });
    await expect(mine).toHaveCount(1);
    await expect(mine).toContainText("Đã đóng cửa");
    await expectNoRunEvidence(page);

    expect(await listAdminReports(adminToken, scheduleId)).toHaveLength(1);
  });

  test("T05.3-AC-2: a member outside the participants reports after the creator is suspended, and a fellow member sees it", async () => {
    const adminToken = await administrator();
    const [an, linh, minh] = await Promise.all([
      seedAccount("An"),
      seedAccount("Linh"),
      seedAccount("Minh"),
    ]);
    const { groupId, token } = await group(an, [linh, minh]);
    const scheduleId = await saveStopSchedule(token(an), [tripDate(2)], {
      groupId,
      participantIds: [an.accountId, minh.accountId],
    });
    const state = await getPlanningScheduleState(scheduleId);
    const participants = state!.schedules[0]!.revisions[0]!.participants;
    expect(participants.map((p) => p.accountId).sort()).toEqual(
      [an.accountId, minh.accountId].sort(),
    );
    expect((await setAccountStatus(an.email, "suspended")).status).toBe(200);

    const reporter = await sessions.open(linh);
    await openScheduleReports(reporter.page, scheduleId);
    await reportStop(reporter.page, {
      placeName: PLACES.postOffice.name,
      reason: "wrong_price",
    });

    const fellow = await sessions.open(minh);
    const section = await openScheduleReports(fellow.page, scheduleId);
    const card = section.getByRole("listitem");
    await expect(card).toHaveCount(1);
    await expect(card).toContainText("Sai giá");
    await expect(card).toContainText("Linh");
    await expect(card).not.toContainText("Của bạn");

    expect(await listAdminReports(adminToken, scheduleId)).toHaveLength(1);
  });

  test("T05.3-AC-3: nobody outside the authority records a report", async () => {
    const admin = await seedAccount("An Admin", "admin");
    const adminToken = await apiAccessToken(admin);
    const [linh, minh, outsider, shop] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("Outsider"),
      seedAccount("Shop", "business"),
    ]);
    const { groupId, token } = await group(linh, [minh]);
    const scheduleId = await saveStopSchedule(token(linh), [tripDate(2)], {
      groupId,
    });
    const control = await fileStopReport(token(linh), scheduleId, "closed");
    const recorded = async (accountId?: string) =>
      (await listAdminReports(adminToken, accountId ? undefined : scheduleId))
        .filter((r) => !accountId || r.reporter.accountId === accountId)
        .map((r) => r.reportId);
    expect(await recorded()).toEqual([control]);

    const heading = (page: Page, name: string) =>
      page.getByRole("heading", { name });
    const stranger = await sessions.open(outsider);
    await stranger.page.goto(`/schedules/${scheduleId}`);
    await expect(
      heading(stranger.page, "Không tìm thấy lịch trình"),
    ).toBeVisible();
    await expect(reportActions(stranger.page)).toHaveCount(0);

    for (const account of [shop, admin]) {
      const { page } = await sessions.open(account);
      await page.goto(`/schedules/${scheduleId}`);
      await expect(
        heading(page, "Tài khoản này không lập được kế hoạch"),
      ).toBeVisible();
      await expect(reportActions(page)).toHaveCount(0);
    }

    // Suspended with the report dialog already open: the submission is denied.
    const suspended = await sessions.open(minh);
    await openScheduleReports(suspended.page, scheduleId);
    const dialog = await openReportDialog(
      suspended.page,
      PLACES.postOffice.name,
    );
    await dialog.getByRole("radio", { name: "Quá xa" }).check();
    expect((await setAccountStatus(minh.email, "suspended")).status).toBe(200);
    const submitted = suspended.page.waitForResponse(
      (res) =>
        res.request().method() === "POST" &&
        res.url().endsWith(`/schedules/${scheduleId}/stop-reports`),
    );
    await dialog.getByRole("button", { name: "Gửi báo cáo" }).click();
    expect((await submitted).status()).toBe(403);
    await expect(
      heading(suspended.page, "Tài khoản này không lập được kế hoạch"),
    ).toBeVisible();
    await expect(reportActions(suspended.page)).toHaveCount(0);

    const visitor = await sessions.openSignedOut();
    await visitor.page.goto(`/schedules/${scheduleId}`);
    await expect(
      heading(visitor.page, "Hãy đăng nhập để lập kế hoạch"),
    ).toBeVisible();
    await expect(reportActions(visitor.page)).toHaveCount(0);

    const draftId = await draftStopPlan(token(linh), [tripDate(3)]);
    const creator = await sessions.open(linh);
    await creator.page.goto(`/plans/${draftId}`);
    await expect(
      creator.page
        .getByTestId("planner-itinerary")
        .getByRole("heading", { name: PLACES.postOffice.name }),
    ).toBeVisible();
    await expect(reportActions(creator.page)).toHaveCount(0);

    // Nothing but the control report, on this schedule or by these accounts.
    expect(await recorded()).toEqual([control]);
    expect(await recorded(linh.accountId)).toEqual([control]);
    for (const account of [minh, outsider, shop, admin]) {
      expect(await recorded(account.accountId)).toEqual([]);
    }
  });

  test("T05.3-AC-4: every reason is accepted on a past trip with no active checked release", async () => {
    const adminToken = await administrator();
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const scheduleId = await saveStopSchedule(token, [tripDate(2)]);
    expect((await backdateSchedule(scheduleId, 3)).status).toBe(200);
    await deactivateReleases();
    expect((await getPlanningReleaseState()).activeRelease).toBeNull();
    const { itinerary } = await readSchedule(token, scheduleId);
    expect(itinerary[0]!.date).toBe(tripDate(-3));

    const { page } = await sessions.open(linh);
    const section = await openScheduleReports(page, scheduleId);
    const reasons: ReportReason[] = [
      "closed",
      "wrong_price",
      "too_far",
      "poor_fit",
    ];
    for (const [done, reason] of reasons.entries()) {
      await reportStop(page, { placeName: PLACES.postOffice.name, reason });
      await expect(section.getByRole("listitem")).toHaveCount(done + 1);
    }
    for (const card of await section.getByRole("listitem").all()) {
      await expect(card).toContainText(PLACES.postOffice.name);
      await expect(card).toContainText("09:00");
    }

    const reports = await listScheduleReports(token, scheduleId);
    expect(reports.map((r) => r.reason).sort()).toEqual([...reasons].sort());
    for (const report of reports) {
      expect(report.stop).toMatchObject({
        stopId: itinerary[0]!.stops[0]!.stopId,
        dayDate: tripDate(-3),
        startMinute: 540,
        endMinute: 585,
        place: {
          placeId: PLACES.postOffice.id,
          nameVi: PLACES.postOffice.name,
        },
      });
    }
    expect(await listAdminReports(adminToken, scheduleId)).toHaveLength(4);
  });

  test("T05.3-AC-5: a report on a replaced stop is stale, and the new stop can be reported after reloading", async () => {
    const adminToken = await administrator();
    const [linh, minh] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
    ]);
    const { groupId, token } = await group(linh, [minh]);
    const scheduleId = await saveStopSchedule(token(linh), [tripDate(2)], {
      groupId,
    });
    const earlier = await fileStopReport(token(minh), scheduleId, "closed");

    const { page } = await sessions.open(linh);
    const section = await openScheduleReports(page, scheduleId);
    await expect(section.getByRole("listitem")).toHaveCount(1);
    await replaceStop(token(minh), scheduleId, {
      placeId: PLACES.palace.id,
      startMinute: 600,
      endMinute: 720,
    });

    const dialog = await openReportDialog(page, PLACES.postOffice.name);
    await dialog.getByRole("radio", { name: "Sai giá" }).check();
    await dialog.getByRole("button", { name: "Gửi báo cáo" }).click();
    await expect(dialog.getByText(STALE_MESSAGE)).toBeVisible();
    expect(
      (await listScheduleReports(token(linh), scheduleId)).map(
        (r) => r.reportId,
      ),
    ).toEqual([earlier]);

    await dialog
      .getByRole("button", { name: "Tải lại phiên bản mới nhất" })
      .click();
    await expect(dialog).toBeHidden();
    const cards = section.getByRole("listitem");
    await expect(cards).toHaveCount(1);
    await expect(cards).toContainText("Phiên bản cũ (v1)");
    await expect(cards).toContainText(PLACES.postOffice.name);

    await reportStop(page, {
      placeName: PLACES.palace.name,
      reason: "wrong_price",
    });
    await expect(cards).toHaveCount(2);
    await expect(
      cards.filter({ hasText: "Phiên bản hiện tại (v2)" }),
    ).toContainText(PLACES.palace.name);
    const reports = await listScheduleReports(token(linh), scheduleId);
    expect(reports.map((r) => [r.revision, r.stop.place.placeId])).toEqual([
      [2, PLACES.palace.id],
      [1, PLACES.postOffice.id],
    ]);
    expect(await listAdminReports(adminToken, scheduleId)).toHaveLength(2);
  });

  test("T05.3-AC-6: the same reason twice is a duplicate; another reason and another member are not", async () => {
    const adminToken = await administrator();
    const [linh, minh] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
    ]);
    const { groupId, token } = await group(linh, [minh]);
    const scheduleId = await saveStopSchedule(token(linh), [tripDate(2)], {
      groupId,
    });
    const first = await sessions.open(linh);
    await openScheduleReports(first.page, scheduleId);
    // A second tab of the same member, with its dialog opened before the
    // first report exists, so the reason is still offered there.
    const secondTab = await first.context.newPage();
    await openScheduleReports(secondTab, scheduleId);
    const dialog = await openReportDialog(secondTab, PLACES.postOffice.name);
    const tooFar = dialog.getByRole("radio", { name: "Quá xa" });
    await tooFar.check();

    await reportStop(first.page, {
      placeName: PLACES.postOffice.name,
      reason: "too_far",
    });
    await dialog.getByRole("button", { name: "Gửi báo cáo" }).click();
    await expect(dialog.getByText(DUPLICATE_MESSAGE)).toBeVisible();
    await expect(tooFar).toBeDisabled();
    expect(await listScheduleReports(token(linh), scheduleId)).toHaveLength(1);
    await dialog.getByRole("button", { name: "Hủy" }).click();

    await reportStop(first.page, {
      placeName: PLACES.postOffice.name,
      reason: "poor_fit",
    });
    const fellow = await sessions.open(minh);
    await openScheduleReports(fellow.page, scheduleId);
    await reportStop(fellow.page, {
      placeName: PLACES.postOffice.name,
      reason: "too_far",
    });

    const recorded = await listAdminReports(adminToken, scheduleId);
    expect(recorded.map((r) => [r.reporter.accountId, r.reason])).toEqual([
      [minh.accountId, "too_far"],
      [linh.accountId, "poor_fit"],
      [linh.accountId, "too_far"],
    ]);
  });

  test("T05.3-AC-7: reporting changes neither the checked place nor the saved schedule", async () => {
    const adminToken = await administrator();
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const scheduleId = await saveStopSchedule(token, [tripDate(2)]);
    const { page } = await sessions.open(linh);
    const placeBefore = await readPlaceFacts(page, PLACES.postOffice.id);
    expect(placeBefore.listedPrice).not.toBe("");
    expect(placeBefore.hours).toHaveLength(7);
    for (const row of placeBefore.hours) {
      expect(row).toContain("07:00");
      expect(row).toContain("19:00");
    }
    const scheduleBefore = await readSchedule(token, scheduleId);
    const stateBefore = await getPlanningScheduleState(scheduleId);

    await openScheduleReports(page, scheduleId);
    await reportStop(page, {
      placeName: PLACES.postOffice.name,
      reason: "wrong_price",
    });
    expect(await listAdminReports(adminToken, scheduleId)).toHaveLength(1);

    expect(await readPlaceFacts(page, PLACES.postOffice.id)).toEqual(
      placeBefore,
    );
    expect(await readSchedule(token, scheduleId)).toEqual(scheduleBefore);
    expect(await getPlanningScheduleState(scheduleId)).toEqual(stateBefore);
    expect(stateBefore!.schedules[0]!.currentRevisionNo).toBe(1);
  });
});
