import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import { getJourneyEnv } from "../support/journeyHarness.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  administratorToken,
  expectNoRunEvidence,
  fileStopReport,
  listAdminReports,
  listScheduleReports,
  openMyStopReports,
  openScheduleReports,
  prepareTripGroup,
  readReportCards,
  removeGroupMember,
  reportActions,
  saveStopSchedule,
  type ReportCard,
  type ReportReason,
} from "../support/stopReports.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

/** The cards of My Stop Reports and a schedule's report section. */
const cards = (page: Page) => page.getByRole("main").getByRole("listitem");

const showMore = (page: Page) => page.getByRole("button", { name: "Xem thêm" });

/** Runs the action and returns the reports of the list read it causes. */
async function servedBy(
  page: Page,
  action: () => Promise<unknown>,
): Promise<object[]> {
  const list = `${getJourneyEnv().apiUrl}/stop-reports`;
  const response = page.waitForResponse(
    (res) => res.request().method() === "GET" && res.url().startsWith(list),
  );
  await action();
  return ((await (await response).json()) as { items: object[] }).items;
}

function heading(page: Page, name: string) {
  return page.getByRole("heading", { name });
}

test.describe("Traveler stop report lists (FEAT-011-T05.4)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T05.4-AC-1: My Stop Reports pages newest first and filters by reason", async () => {
    const adminToken = await administratorToken();
    const linh = await seedAccount("Linh");
    const { groupId, token } = await prepareTripGroup(linh, []);
    const scheduleIds: string[] = [];
    for (const options of [{}, { groupId }]) {
      for (let i = 0; i < 3; i++) {
        scheduleIds.push(
          await saveStopSchedule(token(linh), [tripDate(2)], options),
        );
      }
    }
    // Filed one after another, across the schedules, so newest first is the
    // exact reverse of this order.
    const filed: ReportCard[] = [];
    const reasons: ReportReason[] = [
      "closed",
      "wrong_price",
      "too_far",
      "poor_fit",
    ];
    for (const reason of reasons) {
      for (const scheduleId of scheduleIds) {
        await fileStopReport(token(linh), scheduleId, reason);
        filed.push({ scheduleId, reason });
      }
    }
    const newestFirst = [...filed].reverse();

    const { page } = await sessions.open(linh);
    const served = await servedBy(page, () => openMyStopReports(page));
    await expect(cards(page)).toHaveCount(20);
    expect(await readReportCards(page)).toEqual(newestFirst.slice(0, 20));

    served.push(...(await servedBy(page, () => showMore(page).click())));
    await expect(cards(page)).toHaveCount(24);
    expect(await readReportCards(page)).toEqual(newestFirst);
    await expect(showMore(page)).toHaveCount(0);
    await expectNoRunEvidence(page);

    served.push(
      ...(await servedBy(page, async () => {
        await page.getByRole("combobox", { name: /^Lý do/ }).click();
        await page.getByRole("option", { name: "Quá xa" }).click();
      })),
    );
    await expect(cards(page)).toHaveCount(6);
    expect(await readReportCards(page)).toEqual(
      newestFirst.filter((card) => card.reason === "too_far"),
    );
    await expect(showMore(page)).toHaveCount(0);
    await expectNoRunEvidence(page);

    // No read of the traveler's list carries run provenance, which the
    // administrator's list of the same reports does.
    expect(served).toHaveLength(30);
    for (const report of served) {
      expect(report).not.toHaveProperty("originatingRunId");
      expect(report).not.toHaveProperty("runEvidence");
    }
    expect(
      (await listAdminReports(adminToken, scheduleIds[0]))[0],
    ).toHaveProperty("originatingRunId", null);
  });

  test("T05.4-AC-2: a member who left the group loses its reports", async () => {
    const [an, linh] = await Promise.all([
      seedAccount("An"),
      seedAccount("Linh"),
    ]);
    const { groupId, token } = await prepareTripGroup(an, [linh]);
    const shared = await saveStopSchedule(token(an), [tripDate(2)], {
      groupId,
    });
    await fileStopReport(token(an), shared, "too_far");
    await fileStopReport(token(linh), shared, "closed");
    const own = await saveStopSchedule(token(linh), [tripDate(2)]);
    await fileStopReport(token(linh), own, "wrong_price");

    const { page } = await sessions.open(linh);
    await openMyStopReports(page);
    await expect(cards(page)).toHaveCount(2);
    expect(await readReportCards(page)).toEqual([
      { scheduleId: own, reason: "wrong_price" },
      { scheduleId: shared, reason: "closed" },
    ]);
    const section = await openScheduleReports(page, shared);
    await expect(section.getByRole("listitem")).toHaveCount(2);

    expect((await removeGroupMember(groupId, linh.email)).status).toBe(204);

    await openMyStopReports(page);
    await expect(cards(page)).toHaveCount(1);
    expect(await readReportCards(page)).toEqual([
      { scheduleId: own, reason: "wrong_price" },
    ]);

    const notFound = async (scheduleId: string) => {
      await page.goto(`/schedules/${scheduleId}`);
      await expect(heading(page, "Không tìm thấy lịch trình")).toBeVisible();
      await expect(cards(page)).toHaveCount(0);
      return page.getByRole("main").innerText();
    };
    const unknown = randomUUID();
    expect(await notFound(shared)).toBe(await notFound(unknown));

    const refused = async (scheduleId: string) => {
      const read = await planningApi<{ type: string }>(
        token(linh),
        "GET",
        `/schedules/${scheduleId}/stop-reports`,
      );
      return [read.status, read.body.type];
    };
    expect(await refused(shared)).toEqual(await refused(unknown));
    expect((await refused(shared))[0]).toBe(404);
    // The report is kept for those who can still read the schedule.
    expect(await listScheduleReports(token(an), shared)).toHaveLength(2);
  });

  test("T05.4-AC-3: a business account is denied both report lists", async () => {
    const [linh, shop] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Shop", "business"),
    ]);
    const token = await apiAccessToken(linh);
    const scheduleId = await saveStopSchedule(token, [tripDate(2)]);
    await fileStopReport(token, scheduleId, "closed");

    // There is a report to withhold.
    const member = await sessions.open(linh);
    await openMyStopReports(member.page);
    await expect(cards(member.page)).toHaveCount(1);
    expect(await readReportCards(member.page)).toEqual([
      { scheduleId, reason: "closed" },
    ]);

    const { page } = await sessions.open(shop);
    await openMyStopReports(page);
    await expect(heading(page, "Không có quyền truy cập (403)")).toBeVisible();
    await expect(cards(page)).toHaveCount(0);

    const section = await openScheduleReports(page, scheduleId);
    await expect(
      heading(page, "Tài khoản này không lập được kế hoạch"),
    ).toBeVisible();
    await expect(section).toHaveCount(0);
    await expect(cards(page)).toHaveCount(0);
    await expect(reportActions(page)).toHaveCount(0);

    // The pages deny without asking; the server denies on its own too.
    const shopToken = await apiAccessToken(shop);
    for (const path of [
      "/stop-reports",
      `/schedules/${scheduleId}/stop-reports`,
    ]) {
      const read = await planningApi<{ type: string }>(shopToken, "GET", path);
      expect(read.status).toBe(403);
      expect(read.body.type).toBe("urn:tripmind:problem:access-denied");
    }
  });
});
