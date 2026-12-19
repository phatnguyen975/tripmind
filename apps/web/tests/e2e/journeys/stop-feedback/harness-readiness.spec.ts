import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { getPlanningScheduleState } from "../support/journeyHarness.js";
import { PLACES } from "../support/plannerPage.js";
import {
  individualStartBody,
  planningApi,
  stop,
  tripDate,
} from "../support/planning.js";
import {
  backdateSchedule,
  openAdminStopReport,
  openAdminStopReports,
  openMyStopReports,
  openScheduleReports,
  removeGroupMember,
  reportStop,
} from "../support/stopReports.js";
import {
  apiAccessToken,
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
} from "../support/travelGroups.js";

interface ScheduleBody {
  days: Array<{ date: string }>;
  itinerary: Array<{
    date: string;
    stops: Array<{ startMinute: number; endMinute: number }>;
  }>;
  type?: string;
}

/**
 * Plans and saves over HTTP a visit to the post office on each of the given
 * dates, and returns the schedule's ID.
 */
async function saveSchedule(
  token: string,
  dates: string[],
  groupId?: string,
): Promise<string> {
  const days = individualStartBody(dates[0]!).days as Array<{ date: string }>;
  const session = await planningApi<{ sessionId: string }>(
    token,
    "POST",
    "/planning-sessions",
    {
      ...(groupId
        ? { scope: "group", groupId }
        : { scope: "individual", individualBudgetVnd: 1_000_000 }),
      days: days.slice(0, dates.length),
      startingPlaceId: PLACES.nguyenHue.id,
    },
  );
  expect(session.status).toBe(201);
  const path = `/planning-sessions/${session.body.sessionId}`;
  const drafted = await planningApi(token, "PUT", `${path}/draft`, {
    draftRevision: 1,
    itinerary: dates.map((date) => ({
      date,
      stops: [stop(PLACES.postOffice.id, 540, 585)],
    })),
  });
  expect(drafted.status).toBe(200);
  const evaluation = await planningApi<{
    inputRevision: number;
    draftRevision: number;
    estimateDigest: string;
  }>(token, "GET", `${path}/evaluation`);
  expect(evaluation.status).toBe(200);
  const saved = await planningApi<{ scheduleId: string }>(
    token,
    "POST",
    "/schedules",
    {
      sessionId: session.body.sessionId,
      inputRevision: evaluation.body.inputRevision,
      draftRevision: evaluation.body.draftRevision,
      estimateDigest: evaluation.body.estimateDigest,
    },
    { "Idempotency-Key": randomUUID() },
  );
  expect(saved.status).toBe(201);
  return saved.body.scheduleId;
}

function readSchedule(token: string, scheduleId: string) {
  return planningApi<ScheduleBody>(token, "GET", `/schedules/${scheduleId}`);
}

interface ListedReport {
  reportId: string;
  stop: { dayDate: string };
}

async function readReports(
  token: string,
  scheduleId: string,
): Promise<ListedReport[]> {
  const listed = await planningApi<{ items: ListedReport[] }>(
    token,
    "GET",
    `/schedules/${scheduleId}/stop-reports`,
  );
  expect(listed.status).toBe(200);
  return listed.body.items;
}

/** Reports the first stop of the first date over HTTP. */
async function reportFirstStop(token: string, scheduleId: string) {
  const schedule = await planningApi<{
    itinerary: Array<{ stops: Array<{ stopId: string }> }>;
  }>(token, "GET", `/schedules/${scheduleId}`);
  const reported = await planningApi(
    token,
    "POST",
    `/schedules/${scheduleId}/stop-reports`,
    {
      revision: 1,
      stopId: schedule.body.itinerary[0]!.stops[0]!.stopId,
      reason: "closed",
    },
  );
  expect(reported.status).toBe(201);
}

test.describe("Stop report journey harness readiness (FEAT-011-T05.1)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T05.1-AC-1: backdates one saved schedule's trip dates and nothing else", async () => {
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const dates = [tripDate(2), tripDate(3)];
    const scheduleId = await saveSchedule(token, dates);
    const otherId = await saveSchedule(token, dates);
    await reportFirstStop(token, scheduleId);
    await reportFirstStop(token, otherId);
    const before = await readSchedule(token, scheduleId);
    const reportsBefore = await readReports(token, scheduleId);
    const otherBefore = await getPlanningScheduleState(otherId);
    const otherReportsBefore = await readReports(token, otherId);

    // The second call moves the two-day trip onto one of its own dates.
    for (const days of [30, 31]) {
      const moved = await backdateSchedule(scheduleId, days);
      expect(moved.status).toBe(200);
      const expected = [tripDate(-days - 1), tripDate(-days)];
      expect(moved.body).toEqual({
        scheduleId,
        startDate: expected[0],
        endDate: expected[1],
      });

      const after = await readSchedule(token, scheduleId);
      expect(after.status).toBe(200);
      expect(after.body.days.map((day) => day.date)).toEqual(expected);
      expect(after.body.itinerary.map((day) => day.date)).toEqual(expected);
      // The times of day do not move with the dates.
      expect(after.body.itinerary.map((day) => day.stops)).toEqual(
        before.body.itinerary.map((day) => day.stops),
      );
      // The report is the same one; only the date it shows for its stop moved.
      expect(await readReports(token, scheduleId)).toEqual(
        reportsBefore.map((report) => ({
          ...report,
          stop: { ...report.stop, dayDate: expected[0] },
        })),
      );
    }
    const state = await getPlanningScheduleState(scheduleId);
    expect(state?.schedules[0]?.currentRevisionNo).toBe(1);
    expect(state?.schedules[0]?.revisions).toHaveLength(1);
    expect(await getPlanningScheduleState(otherId)).toEqual(otherBefore);
    expect(await readReports(token, otherId)).toEqual(otherReportsBefore);

    expect((await backdateSchedule(randomUUID(), 3)).status).toBe(404);
    expect((await backdateSchedule("not-a-schedule", 3)).status).toBe(400);
  });

  test("T05.1-AC-2: removes one group membership and only that account loses the group schedule", async () => {
    const [linh, minh, an] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
    ]);
    const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
      minh,
      an,
    ]);
    const token = (account: typeof linh) => tokens.get(account.accountId)!;
    const budget = await groupsApi(token(linh), "PATCH", `/groups/${groupId}`, {
      groupBudgetVnd: 3_000_000,
    });
    expect(budget.status).toBe(200);
    const scheduleId = await saveSchedule(token(linh), [tripDate(2)], groupId);
    expect((await readSchedule(token(minh), scheduleId)).status).toBe(200);

    expect((await removeGroupMember(groupId, minh.email)).status).toBe(204);

    const lost = await readSchedule(token(minh), scheduleId);
    const unknown = await readSchedule(token(minh), randomUUID());
    expect(lost.status).toBe(404);
    expect(lost.body.type).toBe(unknown.body.type);
    for (const member of [linh, an]) {
      expect((await readSchedule(token(member), scheduleId)).status).toBe(200);
    }

    expect((await removeGroupMember(groupId, linh.email)).status).toBe(409);
    expect((await readSchedule(token(linh), scheduleId)).status).toBe(200);

    expect((await removeGroupMember(groupId, minh.email)).status).toBe(404);
    expect((await removeGroupMember(randomUUID(), an.email)).status).toBe(404);
    expect((await removeGroupMember("not-a-group", an.email)).status).toBe(400);
  });

  test("T05.1-AC-3: reports a stop through the dialog and opens every stop report page", async () => {
    const [linh, admin] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("An Admin", "admin"),
    ]);
    const token = await apiAccessToken(linh);
    const scheduleId = await saveSchedule(token, [tripDate(2)]);
    const { page } = await sessions.open(linh);

    const section = await openScheduleReports(page, scheduleId);
    await expect(
      section.getByText("Chưa có báo cáo nào phù hợp."),
    ).toBeVisible();
    await reportStop(page, {
      placeName: PLACES.postOffice.name,
      reason: "closed",
    });
    await expect(section.getByRole("listitem")).toHaveCount(1);
    const reports = await readReports(token, scheduleId);
    expect(reports).toHaveLength(1);
    const reportId = reports[0]!.reportId;

    await openMyStopReports(page);
    await expect(
      page.getByRole("heading", {
        level: 1,
        name: "Báo cáo điểm dừng của tôi",
      }),
    ).toBeVisible();
    await expect(
      page.getByRole("listitem").filter({ hasText: PLACES.postOffice.name }),
    ).toHaveCount(1);

    const adminSession = await sessions.open(admin);
    await openAdminStopReports(adminSession.page, { scheduleId });
    await expect(
      adminSession.page.getByRole("heading", {
        level: 1,
        name: "Quản trị báo cáo điểm dừng",
      }),
    ).toBeVisible();
    await expect(
      adminSession.page
        .getByRole("listitem")
        .filter({ hasText: PLACES.postOffice.name }),
    ).toHaveCount(1);

    await openAdminStopReport(adminSession.page, reportId);
    await expect(
      adminSession.page.getByRole("heading", {
        level: 1,
        name: "Chi tiết báo cáo & Bằng chứng chạy Agent",
      }),
    ).toBeVisible();
    await expect(adminSession.page.getByText(reportId)).toBeVisible();
    await expect(
      adminSession.page.getByText("không có bằng chứng chạy Agent"),
    ).toBeVisible();
  });
});
