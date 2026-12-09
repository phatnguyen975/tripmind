import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import {
  getPlanningScheduleState,
  getPlanningSessionState,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  setStopStart,
  shownStopHeadings,
  startPlanThroughForm,
  storedStopOrder,
  violateRefuseCorrectAndSave,
  waitForStoredDraft,
} from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  apiAccessToken,
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
} from "../support/travelGroups.js";

test.describe("Individual and group planning across member sessions (FEAT-004-T11.3)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T11.3-AC-01: Linh plans alone, adds and moves a stop, and sees the moved stop after a reload", async () => {
    const linh = await seedAccount("Linh");
    const { page } = await sessions.open(linh);
    const day = tripDate(2);

    const sessionId = await startPlanThroughForm(page, {
      date: day,
      budgetVnd: 1_000_000,
    });
    const started = await getPlanningSessionState(sessionId);
    expect(started?.session).toMatchObject({
      creatorId: linh.accountId,
      groupId: null,
      state: "open",
    });
    // Linh's budget is the only budget, and she is the only participant.
    expect(started?.session.request).toMatchObject({
      participantIds: [linh.accountId],
      startingPlaceId: PLACES.nguyenHue.id,
      individualBudgetVnd: 1_000_000,
    });

    await addStopThroughPicker(page, sessionId, PLACES.postOffice);
    await addStopThroughPicker(page, sessionId, PLACES.palace);
    await setStopStart(page, sessionId, PLACES.postOffice, "09:00");
    await setStopStart(page, sessionId, PLACES.palace, "11:00");

    await page
      .getByRole("button", { name: `Chuyển ${PLACES.palace.name} lên` })
      .click();
    await waitForStoredDraft(
      sessionId,
      "the moved stop is stored before the reload",
      (state) => storedStopOrder(state)[0] === PLACES.palace.id,
    );

    await page.reload();
    await expect(
      page.getByRole("heading", { level: 1, name: "Lập lịch trình" }),
    ).toBeVisible();
    const moved = await waitForStoredDraft(
      sessionId,
      "the moved stop is stored first",
      (state) => storedStopOrder(state)[0] === PLACES.palace.id,
    );
    expect(storedStopOrder(moved)).toEqual([
      PLACES.palace.id,
      PLACES.postOffice.id,
    ]);
    await expect(shownStopHeadings(page)).toHaveText([
      new RegExp(`${PLACES.palace.name}$`),
      new RegExp(`${PLACES.postOffice.name}$`),
    ]);
  });

  test("T11.3-AC-03: Linh's opening-period violation is shown as text and refused, then corrected and saved once", async () => {
    const linh = await seedAccount("Linh");
    const { page } = await sessions.open(linh);
    const token = await apiAccessToken(linh);
    const sessionId = await startPlanThroughForm(page, { date: tripDate(2) });
    await addStopThroughPicker(page, sessionId, PLACES.postOffice);

    // The post office closes at 19:00, so a 45-minute visit from 18:30 runs
    // past closing while staying inside the 08:00–21:00 trip hours.
    await violateRefuseCorrectAndSave(page, sessionId, {
      place: PLACES.postOffice,
      violatingStart: "18:30",
      correctedStart: "09:00",
      token,
    });
  });

  test("T11.3-AC-02 & AC-04: Minh plans for the group and Linh and An see his saved schedule in their own sessions", async () => {
    const [linh, minh, an, bao] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
      seedAccount("Bao"),
    ]);
    const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
      minh,
      an,
    ]);
    const budget = await groupsApi(
      tokens.get(linh.accountId) ?? "",
      "PATCH",
      `/groups/${groupId}`,
      { groupBudgetVnd: 3_000_000 },
    );
    expect(budget.status).toBe(200);

    // AC-02: Minh starts a group session and the draft survives a reload.
    const planner = await sessions.open(minh);
    const sessionId = await startPlanThroughForm(planner.page, {
      groupName: "Saigon Weekend",
      date: tripDate(2),
    });
    const started = await getPlanningSessionState(sessionId);
    expect(started?.session).toMatchObject({
      creatorId: minh.accountId,
      groupId,
      state: "open",
    });
    const participantIds = [linh, minh, an].map((m) => m.accountId).sort();
    expect(
      [...((started?.session.request.participantIds as string[]) ?? [])].sort(),
    ).toEqual(participantIds);

    await addStopThroughPicker(planner.page, sessionId, PLACES.postOffice);
    const before = await getPlanningSessionState(sessionId);
    await planner.page.reload();
    await expect(
      planner.page.getByRole("heading", { level: 1, name: "Lập lịch trình" }),
    ).toBeVisible();
    for (const member of [linh, minh, an]) {
      await expect(
        planner.page.getByRole("checkbox", {
          name: new RegExp(member.displayName),
        }),
      ).toBeChecked();
    }
    await expect(
      planner.page.getByText(/^Ngân sách nhóm 3\.000\.000\s₫ \(theo nhóm\)$/),
    ).toBeVisible();
    await expect(shownStopHeadings(planner.page)).toHaveText([
      new RegExp(`${PLACES.postOffice.name}$`),
    ]);
    const after = await getPlanningSessionState(sessionId);
    expect(after?.session.request).toEqual(before?.session.request);
    expect(after?.session.draft).toEqual(before?.session.draft);
    expect(after?.session.draftRevision).toBe(before?.session.draftRevision);
    expect(after?.session.inputRevision).toBe(before?.session.inputRevision);

    // AC-03: the opening-period violation is refused, corrected and saved.
    const scheduleId = await violateRefuseCorrectAndSave(
      planner.page,
      sessionId,
      {
        place: PLACES.postOffice,
        violatingStart: "18:30",
        correctedStart: "09:00",
        token: tokens.get(minh.accountId) ?? "",
      },
    );
    await expect(
      planner.page.getByText(
        "Đã lưu lịch trình và chia sẻ với nhóm Saigon Weekend.",
      ),
    ).toBeVisible();
    const persisted = await getPlanningScheduleState(scheduleId);
    expect(persisted?.schedules).toHaveLength(1);
    const revision = persisted?.schedules[0]?.revisions[0];
    expect(persisted?.schedules[0]).toMatchObject({
      creatorId: minh.accountId,
      groupId,
    });
    expect(revision?.budgetVnd).toBe(3_000_000);
    expect(revision?.participants.map((p) => p.accountId).sort()).toEqual(
      participantIds,
    );

    // AC-04: Linh and An each see Minh's saved schedule in their own session.
    for (const member of [linh, an]) {
      const { page } = await sessions.open(member);
      await page.goto("/plans?tab=saved");
      const saved = page.getByRole("list", { name: "Đã lưu" });
      await expect(saved.getByRole("listitem")).toHaveCount(1);
      await expect(
        saved.getByRole("heading", { name: "Nhóm Saigon Weekend" }),
      ).toBeVisible();
      await expect(saved.getByText(/bởi Minh$/)).toBeVisible();
      await expect(saved.getByText("Trong giới hạn")).toBeVisible();

      await saved.getByRole("link", { name: /Xem lịch trình/ }).click();
      await expect(page).toHaveURL(new RegExp(`/schedules/${scheduleId}$`));
      await expect(
        page.getByRole("heading", {
          level: 2,
          name: "Lịch trình",
          exact: true,
        }),
      ).toBeVisible();
      await expect(
        page.getByRole("listitem").filter({ hasText: PLACES.postOffice.name }),
      ).toBeVisible();
      await expect(page.getByText(/bởi Minh$/)).toBeVisible();
      const spending = page.getByRole("region", { name: "Chi phí dự kiến" });
      for (const person of [linh, minh, an]) {
        await expect(spending.getByText(person.displayName)).toBeVisible();
      }
      await expect(
        page.getByRole("region", { name: "Trong giới hạn" }),
      ).toBeVisible();
    }

    // Bao is not in the group: the schedule is refused without disclosure.
    const outsider = await sessions.open(bao);
    await outsider.page.goto(`/schedules/${scheduleId}`);
    await expect(
      outsider.page.getByRole("heading", { name: "Không tìm thấy lịch trình" }),
    ).toBeVisible();
    // The footer names the city, which contains "Minh"; every other word counts.
    const shown = (await outsider.page.locator("body").innerText()).replaceAll(
      "Hồ Chí Minh",
      "",
    );
    for (const secret of [
      "Saigon Weekend",
      "Minh",
      "Linh",
      PLACES.postOffice.name,
    ]) {
      expect(shown).not.toContain(secret);
    }
    await outsider.page.goto("/plans?tab=saved");
    await expect(
      outsider.page.getByRole("heading", { name: "Chưa có lịch trình đã lưu" }),
    ).toBeVisible();

    const baoToken = await apiAccessToken(bao);
    const refused = await planningApi<Record<string, unknown>>(
      baoToken,
      "GET",
      `/schedules/${scheduleId}`,
    );
    const unknown = await planningApi<Record<string, unknown>>(
      baoToken,
      "GET",
      `/schedules/${randomUUID()}`,
    );
    expect(refused.status).toBe(404);
    expect(unknown.status).toBe(404);
    for (const field of ["type", "title", "status", "detail"]) {
      expect(refused.body[field]).toEqual(unknown.body[field]);
    }
    expect(JSON.stringify(refused.body)).toContain("schedule-not-found");
    for (const secret of ["Saigon Weekend", "Minh", "Linh", "p014", groupId]) {
      expect(JSON.stringify(refused.body)).not.toContain(secret);
    }
    const listed = await planningApi<{ items: Array<{ scheduleId: string }> }>(
      baoToken,
      "GET",
      "/schedules",
    );
    expect(listed.status).toBe(200);
    expect(listed.body.items).toEqual([]);
  });
});
