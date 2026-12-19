import { expect, test, type Page } from "@playwright/test";
import {
  confirmAgentRun,
  getModelState,
  openAgentSession,
  proposalTurn,
  queueModelTurns,
  resetModel,
  restartApi,
  startAgentRun,
  waitForRunState,
  type ModelTurn,
} from "../support/agentHarness.js";
import { getPlanningScheduleState } from "../support/journeyHarness.js";
import {
  PLACES,
  saveScheduleFromPlanner,
  setStopStart,
  type JourneyPlace,
} from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  openSharedEditorFromDetail,
  setSharedStopDuration,
  sharedStopCard,
  submitSharedUpdateFromReview,
  triggerSharedCheckAndReview,
} from "../support/sharedSchedulePage.js";
import {
  fileStopReport,
  filterAdminQueue,
  listScheduleReports,
  openAdminStopReport,
  openScheduleReports,
  prepareTripGroup,
  reportStop,
  saveStopSchedule,
} from "../support/stopReports.js";
import {
  apiAccessToken,
  backendLogCursor,
  groupsApi,
  MemberSessions,
  readBackendLogsSince,
  seedAccount,
  setAccountStatus,
} from "../support/travelGroups.js";

const date = tripDate(3);
const CAPS = [912_347, 734_561];

const EVIDENCE = "Bằng chứng chạy Agent (Đã lọc dữ liệu nhạy cảm)";
const DENIED = "Không có quyền truy cập (403)";
const NOT_RECORDED = "Không ghi nhận";
const ORIGINS = { model: "Mô hình", backend: "Hệ thống" };
const OUTCOMES = {
  reserved: "Đã giữ chỗ",
  succeeded: "Thành công",
  rejected: "Bị từ chối",
  interrupted: "Bị gián đoạn",
  failed: "Thất bại",
};

/** Indoor, so no forecast reaches its checks; closed from 11:30 to 13:30. */
const womensMuseum: JourneyPlace = {
  id: "p005",
  name: "Bảo tàng Phụ nữ Nam Bộ",
  search: "Phụ nữ Nam Bộ",
};

/** A generated schedule of the post office, then the museum from `start`. */
function draft(start: string, end: string, travelers: string[]): ModelTurn {
  return {
    output: {
      stops: [
        { place: "p014", start: "09:00", end: "09:45" },
        { place: "p005", start, end },
      ].map((visit) => ({
        date,
        ...visit,
        items: [{ item: `${visit.place}-m1`, qty: 1, for: travelers }],
      })),
    },
  };
}

interface Evidence {
  runId: string;
  repairRoundsUsed: number;
  toolCalls: Array<{
    eventNo: number;
    tool: string | null;
    origin: keyof typeof ORIGINS | null;
    argumentsValid: boolean | null;
    outcome: keyof typeof OUTCOMES;
    durationMs: number | null;
  }>;
  repairs: Array<{ round: number; outcome: keyof typeof OUTCOMES }>;
  blockedViolations: Array<{ code: string }>;
}

/** The report as the API serves it to an administrator. */
async function readDetail(token: string, reportId: string) {
  const read = await planningApi<{
    originatingRunId: string | null;
    runEvidence: Evidence | null;
  }>(token, "GET", `/admin/stop-reports/${reportId}`);
  expect(read.status).toBe(200);
  return read.body;
}

/**
 * A group's Agent Mode schedule whose run repaired one closed visit, edited
 * before its Save, moved to revision 2 by a shared update and then reported
 * by a member on that revision.
 */
async function reportedAgentSchedule(sessions: MemberSessions) {
  const [linh, minh] = await Promise.all([
    seedAccount("Linh"),
    seedAccount("Minh"),
  ]);
  const { groupId, token } = await prepareTripGroup(linh, [minh]);
  for (const [index, member] of [linh, minh].entries()) {
    const set = await groupsApi(
      token(member),
      "PUT",
      `/groups/${groupId}/my-cap`,
      { personalCapVnd: CAPS[index] },
    );
    expect(set.status).toBe(200);
  }
  // Everything written to the backend log from here on counts.
  const cursor = await backendLogCursor();

  const travelers = ["traveler-1", "traveler-2"];
  const sessionId = await openAgentSession(token(linh), {
    scope: "group",
    groupId,
    days: [{ date, opensAtMinute: 480, closesAtMinute: 1260 }],
    startingPlaceId: PLACES.nguyenHue.id,
  });
  const runId = await startAgentRun(
    token(linh),
    sessionId,
    proposalTurn({ date, travelers }),
  );
  await waitForRunState(sessionId, "awaiting_confirmation");
  // The museum closes at 11:30, so the first draft runs into its break.
  await queueModelTurns(
    draft("11:00", "12:00", travelers),
    draft("10:15", "11:15", travelers),
  );
  const confirmed = await confirmAgentRun(token(linh), sessionId, runId);
  expect(confirmed.status).toBe(202);
  const generated = await waitForRunState(sessionId, "completed");
  expect(generated.runs[0]!.repairRounds).toBe(1);

  const { page } = await sessions.open(linh);
  await page.goto(`/plans/${sessionId}`);
  await setStopStart(page, sessionId, womensMuseum, "10:20");
  const scheduleId = await saveScheduleFromPlanner(page);
  await openSharedEditorFromDetail(page, scheduleId);
  await setSharedStopDuration(sharedStopCard(page, PLACES.postOffice.name), 50);
  await triggerSharedCheckAndReview(page);
  await submitSharedUpdateFromReview(page);
  await expect(page).toHaveURL(new RegExp(`/schedules/${scheduleId}$`));
  await expect
    .poll(
      async () =>
        (await getPlanningScheduleState(scheduleId))?.schedules[0]
          ?.currentRevisionNo,
    )
    .toBe(2);
  // The run stays the provenance of both revisions.
  const saved = await getPlanningScheduleState(scheduleId);
  expect(saved!.schedules[0]!.revisions.map((r) => r.originatingRunId)).toEqual(
    [runId, runId],
  );

  const reporter = await sessions.open(minh);
  await openScheduleReports(reporter.page, scheduleId);
  await reportStop(reporter.page, {
    placeName: PLACES.postOffice.name,
    reason: "too_far",
  });
  const [report] = await listScheduleReports(token(linh), scheduleId);
  expect(report!.revision).toBe(2);
  return {
    linh,
    minh,
    runId,
    scheduleId,
    reportId: report!.reportId,
    cursor,
  };
}

const main = (page: Page) => page.getByRole("main");
const cards = (page: Page) => main(page).getByRole("listitem");
const heading = (page: Page, name: string) =>
  page.getByRole("heading", { level: 1, name });

/** A part of the model's instructions that reads the same in a log line. */
async function promptFragment(): Promise<string> {
  const { requests } = await getModelState();
  const { messages } = JSON.parse(requests[0]!.body) as {
    messages: Array<{ role: string; content?: string }>;
  };
  const prompt = messages.find((m) => m.role === "system")!.content!;
  const longest = prompt
    .split(/[\n"\\<>&]/)
    .sort((a, b) => b.length - a.length)[0]!
    .slice(0, 80);
  expect(longest.length).toBeGreaterThan(40);
  expect(requests[0]!.body).toContain(longest);
  return longest;
}

/** The reports and runs that the log says an administrator inspected. */
function inspectedReads(
  log: string,
): Array<{ reportId: string; runId: string }> {
  // Matches the value of a key in either log format.
  const value = (line: string, key: string) =>
    new RegExp(`\\b${key}"?[=:]"?([0-9a-f-]{36})`).exec(line)?.[1] ?? "";
  return log
    .split("\n")
    .filter((line) => line.includes("admin stop report inspected"))
    .map((line) => ({
      reportId: value(line, "reportId"),
      runId: value(line, "runId"),
    }));
}

test.describe("Administrator queue and run evidence (FEAT-011-T05.5)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await sessions.closeAll();
  });

  test("T05.5-AC-1: the administrator finds an Agent report by run and reads its evidence, also after a restart", async () => {
    test.slow();
    const { runId, reportId } = await reportedAgentSchedule(sessions);
    const admin = await seedAccount("An Admin", "admin");
    const adminToken = await apiAccessToken(admin);
    const { page } = await sessions.open(admin);

    await filterAdminQueue(page, { mode: "agent", runId });
    await expect(cards(page)).toHaveCount(1);
    await expect(page).toHaveURL(new RegExp(`\\?mode=agent&runId=${runId}$`));
    for (const text of ["Agent Run", "Phiên bản hiện tại (v2)", "Minh"]) {
      await expect(cards(page)).toContainText(text);
    }
    await cards(page)
      .getByRole("link", { name: PLACES.postOffice.name })
      .click();
    await expect(page).toHaveURL(new RegExp(`/${reportId}$`));

    const detail = await readDetail(adminToken, reportId);
    const served = detail.runEvidence!;
    expect(served.runId).toBe(runId);
    const evidence = page.getByRole("region", { name: EVIDENCE });
    await expect(evidence).toContainText(runId);

    const rows = evidence.getByRole("table").locator("tbody tr");
    await expect(rows).toHaveCount(served.toolCalls.length);
    expect(served.toolCalls.map((call) => call.tool)).toEqual(
      expect.arrayContaining(["get_profile", "compute_cost", "validate_plan"]),
    );
    for (const [index, call] of served.toolCalls.entries()) {
      const [event, tool, origin, valid, outcome, time, duration] = await rows
        .nth(index)
        .locator("th, td")
        .allInnerTexts();
      expect([event, tool, origin, valid, outcome]).toEqual([
        String(call.eventNo),
        call.tool ?? NOT_RECORDED,
        call.origin ? ORIGINS[call.origin] : NOT_RECORDED,
        call.argumentsValid === null
          ? NOT_RECORDED
          : call.argumentsValid
            ? "Hợp lệ"
            : "Không hợp lệ",
        OUTCOMES[call.outcome],
      ]);
      expect(time).toMatch(/\d/);
      expect(duration).toBe(
        call.durationMs === null
          ? NOT_RECORDED
          : `${new Intl.NumberFormat("vi-VN").format(call.durationMs)} ms`,
      );
    }

    expect(served.repairRoundsUsed).toBe(1);
    expect(served.repairs).toHaveLength(1);
    const repairs = evidence
      .getByRole("list", { name: "Các vòng sửa lỗi (Repair Rounds)" })
      .getByRole("listitem");
    await expect(repairs).toHaveCount(1);
    await expect(repairs).toContainText(
      `#1 · ${OUTCOMES[served.repairs[0]!.outcome]}`,
    );
    expect(served.blockedViolations.map((v) => v.code)).toContain(
      "openingPeriod",
    );
    await expect(
      evidence.getByRole("list", {
        name: "Vi phạm bị chặn (Blocked Violations)",
      }),
    ).toContainText("openingPeriod");

    const shown = await evidence.innerText();
    await restartApi();
    await page.reload();
    await expect(evidence).toContainText(runId);
    expect(await evidence.innerText()).toBe(shown);
    expect(await readDetail(adminToken, reportId)).toEqual(detail);
  });

  test("T05.5-AC-2: the detail and the logs hold no email, prompt or cap, and the read is logged with the run", async () => {
    test.slow();
    const { linh, minh, runId, reportId, cursor } =
      await reportedAgentSchedule(sessions);
    const admin = await seedAccount("An Admin", "admin");
    const { page } = await sessions.open(admin);
    const response = page.waitForResponse(
      (res) =>
        res.request().method() === "GET" &&
        res.url().endsWith(`/admin/stop-reports/${reportId}`),
    );
    await openAdminStopReport(page, reportId);
    const body = await (await response).text();
    await expect(page.getByRole("region", { name: EVIDENCE })).toContainText(
      runId,
    );
    const shown = await main(page).innerText();
    const log = await readBackendLogsSince(cursor);

    expect(inspectedReads(log)).toContainEqual({ reportId, runId });
    const fragment = await promptFragment();
    for (const [label, text] of [
      ["the detail page", shown],
      ["the detail response", body],
      ["the backend log", log],
    ] as const) {
      for (const hidden of [linh.email, minh.email, admin.email, fragment]) {
        expect(text.includes(hidden), `${label} holds hidden text`).toBe(false);
      }
      for (const cap of CAPS) {
        const grouped = String(cap).replace(/(\d{3})$/, "[.,]?$1");
        expect(text, `${label} holds a cap`).not.toMatch(
          new RegExp(`(?<![0-9a-f])${grouped}(?![0-9a-f])`),
        );
      }
    }
  });

  test("T05.5-AC-3: a malformed run filter shows the invalid query alert and no report", async () => {
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const scheduleId = await saveStopSchedule(token, [tripDate(2)]);
    await fileStopReport(token, scheduleId, "closed");
    const { page } = await sessions.open(
      await seedAccount("An Admin", "admin"),
    );
    await filterAdminQueue(page, { scheduleId });
    await expect(cards(page)).toHaveCount(1);

    const response = page.waitForResponse((res) =>
      res.url().includes("runId=not-a-run"),
    );
    await page.getByLabel(/^Mã chạy/).fill("not-a-run");
    await page.getByRole("button", { name: "Áp dụng bộ lọc" }).click();
    const refused = await response;
    expect(refused.status()).toBe(400);
    expect(await refused.json()).toMatchObject({
      invalidParameters: [{ name: "runId" }],
    });
    await expect(main(page)).toContainText(
      "Tham số lọc không hợp lệ (400 invalid-stop-report-query)",
    );
    await expect(cards(page)).toHaveCount(0);
  });

  test("T05.5-AC-4: a Manual Mode report states that no run provenance applies", async () => {
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const scheduleId = await saveStopSchedule(token, [tripDate(2)]);
    const reportId = await fileStopReport(token, scheduleId, "closed");
    const admin = await seedAccount("An Admin", "admin");
    const { page } = await sessions.open(admin);

    await filterAdminQueue(page, { mode: "manual", scheduleId });
    await expect(cards(page)).toHaveCount(1);
    await expect(cards(page)).not.toContainText("Agent Run");
    await cards(page)
      .getByRole("link", { name: PLACES.postOffice.name })
      .click();
    await expect(main(page)).toContainText(
      "Lịch trình Manual Mode — không có bằng chứng chạy Agent (originatingRunId: null).",
    );
    await expect(page.getByRole("region", { name: EVIDENCE })).toHaveCount(0);
    await expect(main(page)).not.toContainText("Agent Run");
    const detail = await readDetail(await apiAccessToken(admin), reportId);
    expect(detail.originatingRunId).toBeNull();
  });

  test("T05.5-AC-5: only an active administrator sees the queue and the detail", async () => {
    const [linh, minh, shop, admin] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("Shop", "business"),
      seedAccount("An Admin", "admin"),
    ]);
    const { groupId, token } = await prepareTripGroup(linh, [minh]);
    const scheduleId = await saveStopSchedule(token(linh), [tripDate(2)], {
      groupId,
    });
    const reportId = await fileStopReport(token(minh), scheduleId, "closed");
    const queue = "/admin/stop-reports";
    const paths = [queue, `${queue}/${reportId}`];
    const refused = async (bearer: string | null) => {
      const answers = [];
      for (const path of paths) {
        const read = await planningApi<{ type: string }>(bearer, "GET", path);
        answers.push([read.status, read.body.type.split(":").pop()]);
      }
      return answers;
    };
    const withoutData = async (page: Page) => {
      await expect(cards(page)).toHaveCount(0);
      for (const data of [PLACES.postOffice.name, reportId, "Đã đóng cửa"]) {
        await expect(main(page)).not.toContainText(data);
      }
    };

    // The administrator, while active, sees the report.
    const session = await sessions.open(admin);
    await filterAdminQueue(session.page, { scheduleId });
    await expect(cards(session.page)).toHaveCount(1);
    const adminToken = await apiAccessToken(admin);

    for (const account of [minh, linh, shop]) {
      const { page } = await sessions.open(account);
      for (const path of paths) {
        await page.goto(path);
        await expect(heading(page, DENIED)).toBeVisible();
        await withoutData(page);
      }
      expect(await refused(await apiAccessToken(account))).toEqual([
        [403, "access-denied"],
        [403, "access-denied"],
      ]);
    }

    // Suspended while signed in: the next reads are refused. No full reload,
    // which would only find the session gone.
    expect((await setAccountStatus(admin.email, "suspended")).status).toBe(200);
    await cards(session.page)
      .getByRole("link", { name: PLACES.postOffice.name })
      .click();
    await expect(heading(session.page, DENIED)).toBeVisible();
    await withoutData(session.page);
    await session.page.goBack();
    await expect(session.page).toHaveURL(
      new RegExp(`${queue}\\?scheduleId=${scheduleId}$`),
    );
    await expect(heading(session.page, DENIED)).toBeVisible();
    await withoutData(session.page);
    expect(await refused(adminToken)).toEqual([
      [403, "access-denied"],
      [403, "access-denied"],
    ]);

    const visitor = await sessions.openSignedOut();
    for (const path of paths) {
      await visitor.page.goto(path);
      await expect(
        heading(visitor.page, "Yêu cầu đăng nhập (401)"),
      ).toBeVisible();
      await expect(
        main(visitor.page).getByRole("link", { name: "Đăng nhập" }),
      ).toBeVisible();
      await withoutData(visitor.page);
    }
    expect((await refused(null)).map(([status]) => status)).toEqual([401, 401]);
  });
});
