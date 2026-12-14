import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  FREE_PLACES,
  getModelState,
  proposalTurn,
  queueModelTurns,
  resetModel,
  waitForRunState,
  type Fit,
} from "../support/agentHarness.js";
import {
  getPlanningScheduleState,
  getPlanningSessionState,
} from "../support/journeyHarness.js";
import {
  PLACES,
  reviewPanel,
  saveScheduleFromPlanner,
  shownStopHeadings,
  startPlanThroughForm,
  stopCard,
  storedStopOrder,
} from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  apiAccessToken,
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);
const GROUP = "Saigon Weekend";
/** The priced add-on of the post office. */
const PARKING = "Gửi xe máy (gần Nhà thờ Đức Bà/Đường sách)";
const PARKING_VND = 5_000;

/** One distinct score and sentence for each traveler of the group. */
const FITS: Record<string, Fit> = {
  "traveler-1": { score: 9, rationale: "Địa điểm phù hợp với chuyến đi." },
  "traveler-2": { score: 7, rationale: "Phù hợp để ghé thăm trong ngày." },
  "traveler-3": { score: 0, rationale: "Ít phù hợp với sở thích hiện tại." },
};

const dayFrame = [
  { period: "morning" as const, placeIds: ["p014", "p015"] },
  { period: "afternoon" as const, placeIds: ["p024"] },
];

const startButton = (page: Page) =>
  page.getByRole("button", { name: "Tìm địa điểm", exact: true });
const candidateCards = (page: Page) =>
  page.getByRole("list", { name: "Địa điểm đề xuất" }).locator(":scope > li");

/**
 * Reloads an open Agent workspace before any run: the inputs are stored and
 * shown again, and nothing reached the model.
 */
async function reloadWithoutRun(page: Page, sessionId: string) {
  const before = (await getPlanningSessionState(sessionId))!;
  await page.reload();
  await expect(
    page.getByText("Tìm địa điểm phù hợp trước khi tạo lịch."),
  ).toBeVisible();
  await expect(startButton(page)).toBeVisible();
  await expect(
    page.getByText(PLACES.nguyenHue.name, { exact: false }).first(),
  ).toBeVisible();
  const after = (await getPlanningSessionState(sessionId))!;
  expect(after.session.mode).toBe("agent");
  expect(after.session.request).toEqual(before.session.request);
  expect(after.runs).toEqual([]);
  expect((await getModelState()).requests).toEqual([]);
}

/** The run page of a finished proposal: ten places and the day frame. */
async function openProposal(page: Page, sessionId: string) {
  await waitForRunState(sessionId, "awaiting_confirmation");
  await page.goto(`/plans/${sessionId}/agent`);
  await expect(candidateCards(page)).toHaveCount(FREE_PLACES.length);
  const outline = page.getByRole("region", { name: "Khung lịch dự kiến" });
  await expect(outline.getByText("Buổi sáng")).toBeVisible();
  await expect(outline.getByText("Buổi chiều")).toBeVisible();
}

test.describe("Individual and group Agent journeys (FEAT-006-T12.3)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await sessions.closeAll();
  });

  test("T12.3-AC-01 & AC-02: Linh reloads her individual Agent session, then starts a run for herself", async () => {
    const linh = await seedAccount("Linh");
    const { page } = await sessions.open(linh);
    const sessionId = await startPlanThroughForm(page, { agent: true, date });

    await reloadWithoutRun(page, sessionId);
    await expect(page.getByText(/^Ngân sách 1\.000\.000\s₫$/)).toBeVisible();
    const opened = (await getPlanningSessionState(sessionId))!;
    expect(opened.session).toMatchObject({
      creatorId: linh.accountId,
      groupId: null,
    });
    expect(opened.session.request.participantIds).toEqual([linh.accountId]);

    await queueModelTurns(proposalTurn({ date, dayFrame }));
    await startButton(page).click();
    await openProposal(page, sessionId);

    const { requests } = await getModelState();
    expect(requests).toHaveLength(1);
    expect(requests[0]!.body).toContain("traveler-1");
    expect(requests[0]!.body).not.toContain("traveler-2");
    expect((await getPlanningSessionState(sessionId))!.runs).toHaveLength(1);
  });

  test("T12.3-AC-01 to AC-04: Minh plans with AI for the group, saves explicitly and An reads the schedule", async () => {
    test.slow();
    const [linh, minh, an] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
    ]);
    const members = [linh, minh, an];
    const { groupId, tokens } = await prepareGroup(GROUP, linh, [minh, an]);
    const budget = await groupsApi(
      tokens.get(linh.accountId)!,
      "PATCH",
      `/groups/${groupId}`,
      { groupBudgetVnd: 3_000_000 },
    );
    expect(budget.status).toBe(200);
    const minhToken = tokens.get(minh.accountId)!;
    const anToken = await apiAccessToken(an);

    const { page } = await sessions.open(minh);
    const sessionId = await startPlanThroughForm(page, {
      agent: true,
      groupName: GROUP,
      date,
    });

    await test.step("AC-01: every eligible member is selected by default", async () => {
      await reloadWithoutRun(page, sessionId);
      for (const member of members) {
        await expect(
          page.getByRole("checkbox", { name: new RegExp(member.displayName) }),
        ).toBeChecked();
      }
      const opened = (await getPlanningSessionState(sessionId))!;
      expect(
        [...(opened.session.request.participantIds as string[])].sort(),
      ).toEqual(members.map((m) => m.accountId).sort());

      await queueModelTurns(
        proposalTurn({
          date,
          travelers: Object.keys(FITS),
          fit: (member) => FITS[member]!,
          dayFrame,
        }),
      );
      await startButton(page).click();
    });

    await test.step("AC-02: each place scores every participant", async () => {
      await openProposal(page, sessionId);
      const expected = Object.values(FITS)
        .map(({ score, rationale }) => `${score}/10 ${rationale}`)
        .sort();
      for (const card of await candidateCards(page).all()) {
        await card.getByRole("button", { name: /^Chi tiết / }).click();
        const dialog = page.getByRole("dialog");
        const entries = dialog.getByRole("listitem");
        await expect(entries).toHaveCount(members.length);
        const names: string[] = [];
        const fits: string[] = [];
        for (const entry of await entries.all()) {
          names.push(await entry.locator("span").innerText());
          fits.push(
            `${await entry.locator("strong").innerText()} ${await entry
              .locator("p")
              .last()
              .innerText()}`,
          );
        }
        expect(names.sort()).toEqual(["An", "Linh", "Minh"]);
        expect(fits.sort()).toEqual(expected);
        await dialog.getByRole("button", { name: "Đóng" }).click();
        await expect(dialog).toBeHidden();
      }
    });

    let runId = "";
    await test.step("AC-03: the draft keeps the pin and drops the removed place", async () => {
      await page
        .getByRole("button", { name: `Ghim ${PLACES.postOffice.name}` })
        .click();
      await expect(page.getByText("Đã ghim (1)")).toBeVisible();
      await page
        .getByRole("button", { name: `Loại ${PLACES.starlightBridge.name}` })
        .click();
      await expect(page.getByText("Đã loại (1)")).toBeVisible();

      const travelers = Object.keys(FITS);
      await queueModelTurns({
        output: {
          stops: [
            { place: "p014", start: "09:00", end: "09:45" },
            { place: "p015", start: "10:15", end: "10:55" },
          ].map((visit) => ({
            date,
            ...visit,
            items: [{ item: `${visit.place}-m1`, qty: 1, for: travelers }],
          })),
        },
      });
      await page.getByRole("button", { name: "Xác nhận và tạo lịch" }).click();
      const completed = await waitForRunState(sessionId, "completed");
      runId = completed.runs[0]!.runId;
      expect(completed.runs).toHaveLength(1);
      expect(storedStopOrder(completed)).toEqual(["p014", "p015"]);
      await expect(page.getByText("Đã kiểm tra: hợp lệ")).toBeVisible();
    });

    await test.step("AC-04: Minh edits the draft and the estimate follows", async () => {
      // A valid result is already the draft, so the workspace opens it.
      await page.getByRole("link", { name: "Chỉnh lịch trình" }).click();
      await expect(page).toHaveURL(new RegExp(`/plans/${sessionId}$`));
      await expect(shownStopHeadings(page)).toHaveText([
        new RegExp(`${PLACES.postOffice.name}$`),
        new RegExp(PLACES.cathedral.name),
      ]);
      const estimate = async () => {
        const evaluation = await planningApi<{
          totalVnd: number;
          participants: Array<{ displayName: string; estimateVnd: number }>;
        }>(minhToken, "GET", `/planning-sessions/${sessionId}/evaluation`);
        expect(evaluation.status).toBe(200);
        return [
          evaluation.body.totalVnd,
          evaluation.body.participants.find((p) => p.displayName === "An")!
            .estimateVnd,
        ];
      };
      expect(await estimate()).toEqual([0, 0]);

      const card = stopCard(page, PLACES.postOffice);
      await card.getByText(/^Lựa chọn \(\d+\)$/).click();
      const parkingFor = card
        .getByRole("group", { name: `Áp dụng cho: ${PARKING}` })
        .getByRole("checkbox", { name: "An", exact: true });
      // The box changes once the draft is stored, so `check` can't be used.
      await parkingFor.click();
      await expect(parkingFor).toBeChecked();
      await expect.poll(estimate).toEqual([PARKING_VND, PARKING_VND]);

      const quantity = card.getByRole("spinbutton", {
        name: `Số lượng cho An: ${PARKING}`,
      });
      await quantity.fill("2");
      await quantity.press("Enter");
      await expect.poll(estimate).toEqual([2 * PARKING_VND, 2 * PARKING_VND]);
      await expect(reviewPanel(page)).toContainText(/10\.000\s₫/);
    });

    await test.step("AC-04: An cannot open the draft or the run before Save", async () => {
      const other = await sessions.open(an);
      for (const path of [`/plans/${sessionId}`, `/plans/${sessionId}/agent`]) {
        await other.page.goto(path);
        await expect(
          other.page.getByRole("heading", { name: "Không tìm thấy kế hoạch" }),
        ).toBeVisible();
        const shown = await other.page.getByRole("main").innerText();
        for (const secret of [
          PLACES.postOffice.name,
          PLACES.cathedral.name,
          GROUP,
        ]) {
          expect(shown).not.toContain(secret);
        }
      }

      // Each read answers as it does for a session that does not exist.
      const run = `agent-runs/${runId}`;
      for (const resource of [
        "",
        `/${run}`,
        `/${run}/proposal`,
        `/${run}/result`,
        `/${run}/events`,
      ]) {
        const read = (id: string) =>
          planningApi<Record<string, unknown>>(
            anToken,
            "GET",
            `/planning-sessions/${id}${resource}`,
          );
        const refused = await read(sessionId);
        const unknown = await read(randomUUID());
        expect(refused.status, `GET ${resource}`).toBe(404);
        for (const field of ["type", "title", "status", "detail"]) {
          expect(refused.body[field]).toEqual(unknown.body[field]);
        }
        expect(JSON.stringify(refused.body)).not.toContain("p014");
      }
    });

    await test.step("AC-04: after the explicit Save, An reads the accepted schedule", async () => {
      expect((await getPlanningSessionState(sessionId))!.scheduleCount).toBe(0);
      const scheduleId = await saveScheduleFromPlanner(page);

      const saved = (await getPlanningScheduleState(scheduleId))!;
      expect(saved.session.state).toBe("saved");
      expect(saved.schedules).toHaveLength(1);
      expect(saved.schedules[0]).toMatchObject({
        creatorId: minh.accountId,
        groupId,
        mode: "agent",
      });
      expect(saved.schedules[0]!.revisions).toEqual([
        expect.objectContaining({ originatingRunId: runId }),
      ]);

      const reader = await sessions.open(an);
      await reader.page.goto(`/schedules/${scheduleId}`);
      for (const place of [PLACES.postOffice, PLACES.cathedral]) {
        await expect(
          reader.page.getByRole("listitem").filter({ hasText: place.name }),
        ).toBeVisible();
      }
      await expect(reader.page.getByText(/bởi Minh$/)).toBeVisible();
      const read = await planningApi(
        anToken,
        "GET",
        `/schedules/${scheduleId}`,
      );
      expect(read.status).toBe(200);
    });
  });
});
