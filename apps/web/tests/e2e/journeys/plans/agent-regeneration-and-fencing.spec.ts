import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  draftTurn,
  FREE_PLACES,
  getModelState,
  proposalTurn,
  queueModelTurns,
  releaseModelTurn,
  resetModel,
  toolRoundTurn,
  waitForHeldTurn,
  waitForRunState,
  type ModelTurn,
} from "../support/agentHarness.js";
import { getPlanningSessionState } from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  reviewPanel,
  setStopStart,
  shownStopHeadings,
  startPlanThroughForm,
  stopCard,
  storedStopOrder,
} from "../support/plannerPage.js";
import {
  individualStartBody,
  planningApi,
  tripDate,
} from "../support/planning.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);
const laterDate = tripDate(4);

/** A generated schedule that visits the cathedral instead of the post office. */
const cathedralTurn: ModelTurn = {
  output: {
    stops: [
      {
        date,
        place: "p015",
        start: "10:15",
        end: "10:55",
        items: [{ item: "p015-m1", qty: 1, for: ["traveler-1"] }],
      },
    ],
  },
};

const confirmButton = (page: Page) =>
  page.getByRole("button", { name: "Xác nhận và tạo lịch" });

/** Linh starts an Agent plan through the form and reviews its proposal. */
async function proposeInPlanner(page: Page): Promise<string> {
  const sessionId = await startPlanThroughForm(page, { agent: true, date });
  await queueModelTurns(toolRoundTurn(["traveler-1"]), proposalTurn({ date }));
  await page.getByRole("button", { name: "Tìm địa điểm" }).click();
  await waitForRunState(sessionId, "awaiting_confirmation");
  await openRun(page, sessionId);
  return sessionId;
}

async function openRun(page: Page, sessionId: string) {
  await page.goto(`/plans/${sessionId}/agent`);
  await expect(
    page.getByRole("list", { name: "Địa điểm đề xuất" }).locator(":scope > li"),
  ).toHaveCount(FREE_PLACES.length);
}

/** Confirms the shown selection, so generation runs with the queued turn. */
async function confirmWith(page: Page, turn: ModelTurn) {
  await queueModelTurns(turn);
  await confirmButton(page).click();
}

/** Takes the plan to a checked draft that visits the post office. */
async function generateDraft(page: Page) {
  const sessionId = await proposeInPlanner(page);
  await confirmWith(page, draftTurn(date));
  const state = await waitForRunState(sessionId, "completed");
  expect(storedStopOrder(state)).toEqual(["p014"]);
  return { sessionId, state };
}

/**
 * Opens the finished result's proposal again and removes a place, so the
 * selection can be confirmed once more.
 */
async function reviseSelection(page: Page, sessionId: string) {
  await page.goto(`/plans/${sessionId}/agent`);
  await page.getByRole("button", { name: "Xem lại địa điểm đã chọn" }).click();
  await page
    .getByRole("button", { name: `Loại ${PLACES.starlightBridge.name}` })
    .click();
  await expect(page.getByText("Đã loại (1)")).toBeVisible();
}

/** Changes trip details in the planner and waits until they are stored. */
async function editTrip(
  page: Page,
  sessionId: string,
  change: (dialog: ReturnType<Page["getByRole"]>) => Promise<void>,
) {
  const before = (await getPlanningSessionState(sessionId))!;
  await page.getByRole("button", { name: "Sửa thông tin" }).click();
  const dialog = page.getByRole("dialog", { name: "Sửa thông tin chuyến đi" });
  await change(dialog);
  await dialog.getByRole("button", { name: "Lưu thay đổi" }).click();
  await expect(dialog).toBeHidden();
  await expect
    .poll(
      async () =>
        (await getPlanningSessionState(sessionId))!.session.inputRevision,
    )
    .toBeGreaterThan(before.session.inputRevision);
}

interface Evaluation {
  saveable: boolean;
  inputRevision: number;
  draftRevision: number;
  estimateDigest: string;
  violations: Array<{ code: string }>;
}

async function evaluate(token: string, sessionId: string) {
  const evaluation = await planningApi<Evaluation>(
    token,
    "GET",
    `/planning-sessions/${sessionId}/evaluation`,
  );
  expect(evaluation.status).toBe(200);
  return evaluation.body;
}

/**
 * Starts two other members' runs and holds their turns. The server processes
 * two runs at a time, so both workers must be free for both to be held, and no
 * other run is processed until one is released.
 */
async function occupyBothWorkers() {
  const holds = ["busy-1", "busy-2"];
  for (const hold of holds) {
    const account = await seedAccount("Busy Member");
    const token = await apiAccessToken(account);
    const started = await planningApi<{ sessionId: string }>(
      token,
      "POST",
      "/planning-sessions",
      { ...individualStartBody(date), mode: "agent" },
    );
    expect(started.status).toBe(201);
    await queueModelTurns({ ...proposalTurn({ date }), hold });
    const run = await planningApi(
      token,
      "POST",
      `/planning-sessions/${started.body.sessionId}/agent-runs`,
      { inputRevision: 1 },
      { "Idempotency-Key": randomUUID() },
    );
    expect(run.status).toBe(202);
    await waitForHeldTurn(hold);
  }
  return holds;
}

test.describe("Agent regeneration, cancellation and stale work (FEAT-006-T12.5)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await sessions.closeAll();
  });

  test("T12.5-AC-01: Linh's edit during a held generation stays, and the stale result changes nothing", async () => {
    const linh = await seedAccount("Linh Editor");
    const { page } = await sessions.open(linh);
    const sessionId = await proposeInPlanner(page);
    await confirmWith(page, { ...draftTurn(date), hold: "stale" });
    // The work has started, so the draft it may replace is already fixed.
    await waitForHeldTurn("stale");

    await page.goto(`/plans/${sessionId}`);
    await addStopThroughPicker(page, sessionId, PLACES.palace);
    const edited = (await getPlanningSessionState(sessionId))!;
    expect(storedStopOrder(edited)).toEqual(["p013"]);

    await releaseModelTurn("stale");
    const done = await waitForRunState(sessionId, "completed");

    // A checked result exists and was withheld from the draft.
    const result = await planningApi<{
      appliedDraftRevision: number | null;
      validation: { state: string };
    }>(
      await apiAccessToken(linh),
      "GET",
      `/planning-sessions/${sessionId}/agent-runs/${done.runs[0]!.runId}/result`,
    );
    expect(result.body.validation.state).toBe("valid");
    expect(result.body.appliedDraftRevision).toBeNull();

    await page.reload();
    await expect(shownStopHeadings(page)).toHaveText([
      new RegExp(PLACES.palace.name),
    ]);
    const after = (await getPlanningSessionState(sessionId))!;
    expect(after.session.draft).toEqual(edited.session.draft);
    expect(after.session.draftRevision).toBe(edited.session.draftRevision);
    expect(after.scheduleCount).toBe(0);
  });

  test("T12.5-AC-02: a revised selection regenerates on the same run while the draft stays editable", async () => {
    const linh = await seedAccount("Linh Reselects");
    const { page } = await sessions.open(linh);
    const { sessionId, state: first } = await generateDraft(page);
    const [run] = first.runs;
    expect(run!.toolAttempts).toBe(5);

    await reviseSelection(page, sessionId);
    await confirmWith(page, { ...cathedralTurn, hold: "again" });
    await waitForHeldTurn("again");

    const pending = (await getPlanningSessionState(sessionId))!;
    expect(pending.runs).toEqual([
      expect.objectContaining({
        runId: run!.runId,
        stage: "generation",
        state: "processing",
        selectionRevision: 2,
        toolAttempts: 5,
      }),
    ]);
    expect(pending.session.draft).toEqual(first.session.draft);

    // No edit is stored here: it would withhold the second result, as in AC-01.
    await page.goto(`/plans/${sessionId}`);
    await expect(shownStopHeadings(page)).toHaveText([
      new RegExp(PLACES.postOffice.name),
    ]);
    await expect(
      stopCard(page, PLACES.postOffice).getByLabel("Giờ bắt đầu"),
    ).toBeEditable();
    await expect(
      page.getByRole("button", { name: "Thêm điểm dừng" }),
    ).toBeEnabled();

    await releaseModelTurn("again");
    const second = await waitForRunState(sessionId, "completed");
    expect(second.runs).toEqual([
      expect.objectContaining({ runId: run!.runId, toolAttempts: 7 }),
    ]);
    expect(second.runs[0]!.processingMs).toBeGreaterThanOrEqual(
      run!.processingMs,
    );
    expect(storedStopOrder(second)).toEqual(["p015"]);
  });

  test("T12.5-AC-03: a changed starting point needs a new run and a new confirmation", async () => {
    const linh = await seedAccount("Linh Moves");
    const { page } = await sessions.open(linh);
    const { sessionId, state: first } = await generateDraft(page);

    await page.goto(`/plans/${sessionId}`);
    await editTrip(page, sessionId, async (dialog) => {
      const start = dialog.getByRole("combobox", { name: /Điểm xuất phát/ });
      await start.fill(PLACES.palace.search);
      await page.getByRole("option", { name: PLACES.palace.name }).click();
    });

    // The change starts nothing by itself.
    const changed = (await getPlanningSessionState(sessionId))!;
    expect(changed.runs).toEqual(first.runs);
    await expect(
      page.getByText("Lượt chạy này dùng thông tin chuyến đi cũ.", {
        exact: false,
      }),
    ).toBeVisible();

    await queueModelTurns(
      toolRoundTurn(["traveler-1"]),
      proposalTurn({ date }),
    );
    await page.getByRole("button", { name: "Tìm đề xuất mới" }).click();
    await expect
      .poll(async () => (await getPlanningSessionState(sessionId))!.runs.length)
      .toBe(2);
    const proposed = await waitForRunState(sessionId, "awaiting_confirmation");
    const [earlier, next] = proposed.runs;
    expect(earlier).toEqual(first.runs[0]);
    expect(next!.runId).not.toBe(earlier!.runId);
    expect(next).toMatchObject({ stage: "proposal", selectionRevision: 1 });
    expect(
      (await getModelState()).requests.filter((r) => r.stage === "draft"),
    ).toHaveLength(1);
    expect(proposed.session.draft).toEqual(first.session.draft);
    await openRun(page, sessionId);
    await expect(confirmButton(page)).toBeVisible();

    // The earlier draft is still edited and re-evaluated.
    await page.goto(`/plans/${sessionId}`);
    await setStopStart(page, sessionId, PLACES.postOffice, "10:00");
    const evaluation = await evaluate(await apiAccessToken(linh), sessionId);
    expect(evaluation.inputRevision).toBe(proposed.session.inputRevision);
    expect(evaluation.draftRevision).toBeGreaterThan(
      first.session.draftRevision,
    );
  });

  test("T12.5-AC-04: changing the date while generation is queued cancels it and keeps the draft", async () => {
    const linh = await seedAccount("Linh Redates");
    const { page } = await sessions.open(linh);
    const { sessionId } = await generateDraft(page);

    const busy = await occupyBothWorkers();
    await reviseSelection(page, sessionId);
    // A valid schedule that would replace the draft if it were ever generated.
    await confirmWith(page, cathedralTurn);
    const queued = await waitForRunState(sessionId, "queued");
    expect(queued.runs).toEqual([
      expect.objectContaining({ stage: "generation" }),
    ]);

    await page.goto(`/plans/${sessionId}`);
    await editTrip(page, sessionId, async (dialog) => {
      await dialog.getByLabel("Ngày bắt đầu").fill(laterDate);
    });
    const cancelled = await waitForRunState(
      sessionId,
      "cancelled/inputsChanged",
    );
    expect(cancelled.session.draft).toEqual(queued.session.draft);
    for (const hold of busy) await releaseModelTurn(hold);

    // The older confirmation replays the cancelled run and queues nothing.
    const token = await apiAccessToken(linh);
    const replayed = await planningApi<{ state: string }>(
      token,
      "POST",
      `/planning-sessions/${sessionId}/agent-runs/${cancelled.runs[0]!.runId}/confirmation`,
      { selectionRevision: 2 },
    );
    expect(replayed.status).toBe(200);
    expect(replayed.body.state).toBe("cancelled");

    // The draft is reviewed against the new date, then corrected.
    const stale = await evaluate(token, sessionId);
    expect(stale.violations.map((v) => v.code)).toEqual(["outsideTripDates"]);
    const card = stopCard(page, PLACES.postOffice);
    await expect(card.locator('[data-tone="violation"]')).toBeVisible();
    await card.getByRole("button", { name: "Chuyển sang ngày" }).click();
    await page.getByRole("menuitem").click();
    await expect
      .poll(async () => (await evaluate(token, sessionId)).violations)
      .toEqual([]);
    await expect(
      reviewPanel(page).getByText("Không có vấn đề nào"),
    ).toBeVisible();
    await expect(
      reviewPanel(page).getByRole("button", { name: "Lưu lịch trình" }),
    ).toBeEnabled();

    const after = (await getPlanningSessionState(sessionId))!;
    expect(after.runs).toEqual(cancelled.runs);
    expect(storedStopOrder(after)).toEqual(["p014"]);
    const model = await getModelState();
    // The queued schedule was never asked for.
    expect(model.pending).toBe(1);
    expect(model.requests.filter((r) => r.stage === "draft")).toHaveLength(1);
  });

  test("T12.5-AC-05: cancelling during a held generation stops the run and refuses a later Save", async () => {
    const linh = await seedAccount("Linh Cancels");
    const { page } = await sessions.open(linh);
    const { sessionId } = await generateDraft(page);
    await reviseSelection(page, sessionId);
    // A valid schedule that would replace the draft if it were not cancelled.
    await confirmWith(page, { ...cathedralTurn, hold: "cancelled" });
    await waitForHeldTurn("cancelled");
    const token = await apiAccessToken(linh);
    const reviewed = await evaluate(token, sessionId);
    expect(reviewed.saveable).toBe(true);

    await page.goto("/plans");
    await page.getByRole("button", { name: /^Huỷ bản nháp ·/ }).click();
    await page
      .getByRole("dialog", { name: "Huỷ bản nháp này?" })
      .getByRole("button", { name: "Huỷ bản nháp", exact: true })
      .click();
    const cancelled = await waitForRunState(sessionId, "cancelled/cancelled");
    expect(cancelled.session.state).toBe("cancelled");

    await releaseModelTurn("cancelled");
    // Both workers are free again, so the late result has been handled.
    await occupyBothWorkers();

    const refused = await planningApi<{ type: string }>(
      token,
      "POST",
      "/schedules",
      {
        sessionId,
        inputRevision: reviewed.inputRevision,
        draftRevision: reviewed.draftRevision,
        estimateDigest: reviewed.estimateDigest,
      },
      { "Idempotency-Key": randomUUID() },
    );
    expect(refused.status).toBe(409);
    expect(refused.body.type).toBe(
      "urn:tripmind:problem:planning-session-closed",
    );
    await page.goto(`/plans/${sessionId}`);
    await expect(page.getByText("Bản nháp đã bị huỷ.")).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Lưu lịch trình" }),
    ).toHaveCount(0);

    const after = (await getPlanningSessionState(sessionId))!;
    expect(after.runs).toEqual(cancelled.runs);
    expect(after.session).toEqual(cancelled.session);
    expect(storedStopOrder(after)).toEqual(["p014"]);
    expect(after.scheduleCount).toBe(0);
  });
});
