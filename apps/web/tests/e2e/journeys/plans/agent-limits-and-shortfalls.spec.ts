import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  activateShortfallRelease,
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
  type Fit,
  type ModelTurn,
} from "../support/agentHarness.js";
import {
  getPlanningSessionState,
  restoreHcmR1,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  setStopStart,
  storedStopOrder,
} from "../support/plannerPage.js";
import {
  individualStartBody,
  planningApi,
  tripDate,
} from "../support/planning.js";
import {
  apiAccessToken,
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);
const oneDay = (individualStartBody(date).days as unknown[]).slice(0, 1);
const RESULT = "Kết quả lập lịch";

/**
 * A generated visit to an indoor place, so no forecast adds a violation. The
 * post office closes at 19:00 and the trip day at 21:00.
 */
const visit = (place: "p005" | "p014", start: string, end: string) => ({
  date,
  place,
  start,
  end,
  items: [{ item: `${place}-m1`, qty: 1, for: ["traveler-1"] }],
});
const schedule = (...stops: Array<ReturnType<typeof visit>>): ModelTurn => ({
  output: { stops },
});
/** One violation: the visit is after the post office closes. */
const late = (start: string, end: string) =>
  schedule(visit("p014", start, end));
/** Two violations: after closing and after the trip day ends. */
const tooLate = schedule(visit("p014", "21:30", "22:00"));

/** A turn of a repair round that reads one menu before answering. */
const menuTurn: ModelTurn = {
  toolCalls: [{ name: "get_menu", arguments: { places: ["p014"] } }],
};

/** A turn that no stopped run may ever ask for. */
const sentinel = draftTurn(date);

async function startRunOf(
  token: string,
  body: Record<string, unknown>,
  ...turns: ModelTurn[]
) {
  const started = await planningApi<{ sessionId: string }>(
    token,
    "POST",
    "/planning-sessions",
    { ...body, mode: "agent" },
  );
  expect(started.status).toBe(201);
  const { sessionId } = started.body;
  await queueModelTurns(...turns);
  const run = await planningApi<{ runId: string }>(
    token,
    "POST",
    `/planning-sessions/${sessionId}/agent-runs`,
    { inputRevision: 1 },
    { "Idempotency-Key": randomUUID() },
  );
  expect(run.status).toBe(202);
  return { sessionId, runId: run.body.runId };
}

/** Starts an individual one-day Agent run of a new member. */
async function startedRun(name: string, ...turns: ModelTurn[]) {
  const account = await seedAccount(name);
  const token = await apiAccessToken(account);
  const run = await startRunOf(
    token,
    { ...individualStartBody(date), days: oneDay },
    ...turns,
  );
  return { account, token, ...run };
}

type Run = Awaited<ReturnType<typeof startedRun>>;

const runPath = ({ sessionId, runId }: { sessionId: string; runId: string }) =>
  `/planning-sessions/${sessionId}/agent-runs/${runId}`;

const confirm = (run: { token: string; sessionId: string; runId: string }) =>
  planningApi<{ type?: string }>(
    run.token,
    "POST",
    `${runPath(run)}/confirmation`,
    { selectionRevision: 1 },
  );

/** Takes a run to its proposal and confirms it, so it generates with the turns. */
async function generatingRun(run: Run, ...turns: ModelTurn[]) {
  await waitForRunState(run.sessionId, "awaiting_confirmation");
  await queueModelTurns(...turns);
  expect((await confirm(run)).status).toBe(202);
}

async function snapshot(run: {
  token: string;
  sessionId: string;
  runId: string;
}) {
  const read = await planningApi<{
    resultAvailable: boolean;
    outcome: { code: string; message: string; severity: string };
  }>(run.token, "GET", runPath(run));
  expect(read.status).toBe(200);
  return read.body;
}

/** The sentinel is still queued, and nothing more is asked or counted. */
async function expectNoFurtherDispatch(sessionId: string) {
  const settled = (await getPlanningSessionState(sessionId))!.runs;
  const { pending, requests } = await getModelState();
  expect(pending).toBe(1);
  // The workers look for work every second.
  await new Promise((resolve) => setTimeout(resolve, 2_500));
  expect((await getModelState()).requests).toHaveLength(requests.length);
  expect((await getPlanningSessionState(sessionId))!.runs).toEqual(settled);
}

/** The run's warning is announced as an alert, written and drawn in red. */
async function expectRedWarning(page: Page, title: string, message: string) {
  const warning = page.getByRole("alert").filter({ hasText: title });
  await expect(warning).toContainText(message);
  const [red, green, blue] = await warning.evaluate((node) => {
    const canvas = document.createElement("canvas").getContext("2d")!;
    canvas.fillStyle = getComputedStyle(node).color;
    canvas.fillRect(0, 0, 1, 1);
    return [...canvas.getImageData(0, 0, 1, 1).data];
  });
  expect(red).toBeGreaterThan(green! + 50);
  expect(red).toBeGreaterThan(blue! + 50);
}

/** The result shown is the checked draft with these visits and violations. */
async function expectCheckedDraft(
  page: Page,
  times: string[],
  violations: number,
) {
  const result = page.getByRole("region", { name: RESULT });
  await expect(
    result.getByText(`Đã kiểm tra: có vi phạm (${violations})`),
  ).toBeVisible();
  await expect(result.getByText(/^\d\d:\d\d–\d\d:\d\d$/)).toHaveText(times);
}

const confirmButton = (page: Page) =>
  page.getByRole("button", { name: "Xác nhận và tạo lịch" });

test.describe("Agent shortfalls, refused proposals and limits (FEAT-006-T12.6)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await restoreHcmR1();
    await sessions.closeAll();
  });

  /** Opens the finished run and checks the limit that stopped it. */
  async function expectLimit(
    run: Run,
    code: string,
    title: string,
    times: string[],
    violations: number,
  ) {
    await waitForRunState(run.sessionId, `limited/${code}`);
    const { outcome } = await snapshot(run);
    expect(outcome).toMatchObject({ code, severity: "error" });
    const { page } = await sessions.open(run.account);
    await page.goto(`/plans/${run.sessionId}/agent`);
    await expectRedWarning(page, title, outcome.message);
    await expectCheckedDraft(page, times, violations);
    // A limited result never replaces the draft on its own.
    expect(
      storedStopOrder(await getPlanningSessionState(run.sessionId)),
    ).toEqual([]);
    await expectNoFurtherDispatch(run.sessionId);
  }

  test("T12.6-AC-01: seven eligible places are explained and cannot be confirmed", async () => {
    await activateShortfallRelease();
    const linh = await startedRun(
      "Linh Short",
      proposalTurn({ date, places: FREE_PLACES.slice(0, 7) }),
      sentinel,
    );
    await waitForRunState(linh.sessionId, "failed/candidateShortfall");
    const { outcome } = await snapshot(linh);

    const { page } = await sessions.open(linh.account);
    await page.goto(`/plans/${linh.sessionId}/agent`);
    await expect(
      page
        .getByRole("list", { name: "Địa điểm đề xuất" })
        .locator(":scope > li"),
    ).toHaveCount(7);
    await expect(
      page.getByRole("heading", { name: "Chưa đủ địa điểm để tạo lịch" }),
    ).toBeVisible();
    await expect(page.getByText(outcome.message)).toBeVisible();
    await expect(confirmButton(page)).toHaveCount(0);

    const before = (await getPlanningSessionState(linh.sessionId))!;
    const refused = await confirm(linh);
    expect(refused.status).toBe(409);
    expect(refused.body.type).toBe(
      "urn:tripmind:problem:agent-selection-not-confirmable",
    );
    expect((await getPlanningSessionState(linh.sessionId))!.runs).toEqual(
      before.runs,
    );
    await expectNoFurtherDispatch(linh.sessionId);
  });

  test("T12.6-AC-02: a proposal with defective scoring is never offered", async () => {
    test.slow();
    const [linh, minh] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
    ]);
    const { groupId, tokens } = await prepareGroup("Scoring", linh, [minh]);
    const token = tokens.get(linh.accountId)!;
    const budget = await groupsApi(token, "PATCH", `/groups/${groupId}`, {
      groupBudgetVnd: 3_000_000,
    });
    expect(budget.status).toBe(200);
    const body = {
      scope: "group",
      groupId,
      days: oneDay,
      startingPlaceId: "p017",
    };
    const travelers = ["traveler-1", "traveler-2"];
    /** A complete proposal for both, with one score optionally changed. */
    const proposal = (
      change?: (
        scores: Array<{ member: string } & Fit>,
      ) => Array<{ member: string } & Fit>,
    ): ModelTurn => {
      const turn = proposalTurn({ date, travelers });
      const output = turn.output as {
        candidates: Array<{ scores: Array<{ member: string } & Fit> }>;
      };
      const [first] = output.candidates;
      if (change) first!.scores = change(first!.scores);
      return turn;
    };
    const { page } = await sessions.open(linh);

    // The unchanged proposal is offered, so each defect alone is refused.
    const control = await startRunOf(
      token,
      body,
      toolRoundTurn(travelers),
      proposal(),
    );
    await waitForRunState(control.sessionId, "awaiting_confirmation");
    await page.goto(`/plans/${control.sessionId}/agent`);
    await expect(confirmButton(page)).toBeVisible();

    const defects = {
      "a missing score": proposal((scores) => scores.slice(0, 1)),
      "a score of 11": proposal(([first, second]) => [
        { ...first!, score: 11 },
        second!,
      ]),
      "an invented opening time": proposal(([first, second]) => [
        { ...first!, rationale: "Nơi này mở cửa lúc 03:15." },
        second!,
      ]),
    };
    for (const [defect, turn] of Object.entries(defects)) {
      await test.step(defect, async () => {
        await resetModel();
        const run = await startRunOf(
          token,
          body,
          toolRoundTurn(travelers),
          turn,
          sentinel,
        );
        await waitForRunState(run.sessionId, "failed/invalidModelOutput");
        const { outcome } = await snapshot({ token, ...run });

        await page.goto(`/plans/${run.sessionId}/agent`);
        await expectRedWarning(page, "Lượt chạy gặp lỗi", outcome.message);
        await expect(confirmButton(page)).toHaveCount(0);
        const refused = await confirm({ token, ...run });
        expect(refused.status).toBe(409);
        expect(refused.body.type).toBe(
          "urn:tripmind:problem:agent-selection-not-confirmable",
        );
        await expectNoFurtherDispatch(run.sessionId);
      });
    }
  });

  test("T12.6-AC-03: at twelve counted calls the checked draft with fewer violations is offered", async () => {
    // Three calls of the proposal, five of a repair and two checks of each
    // draft.
    const linh = await startedRun(
      "Linh Calls",
      toolRoundTurn(["traveler-1"]),
      proposalTurn({ date }),
    );
    await generatingRun(
      linh,
      {
        toolCalls: Array.from({ length: 5 }, () => menuTurn.toolCalls![0]!),
      },
      late("19:30", "20:00"),
      tooLate,
      sentinel,
    );

    await expectLimit(
      linh,
      "toolLimit",
      "Đã đạt giới hạn lượt dùng công cụ",
      ["19:30–20:00"],
      1,
    );
    const [run] = (await getPlanningSessionState(linh.sessionId))!.runs;
    expect(run).toMatchObject({ toolAttempts: 12, repairRounds: 1 });
  });

  test("T12.6-AC-03: after both repair rounds the most recently checked tied draft is offered", async () => {
    const linh = await startedRun("Linh Repairs", proposalTurn({ date }));
    await generatingRun(
      linh,
      late("19:10", "19:40"),
      late("19:30", "20:00"),
      schedule(
        visit("p005", "19:00", "19:20"),
        visit("p014", "21:30", "22:00"),
      ),
      sentinel,
    );

    await expectLimit(
      linh,
      "repairLimit",
      "Đã đạt giới hạn số lần sửa lịch",
      ["19:30–20:00"],
      1,
    );
    const [run] = (await getPlanningSessionState(linh.sessionId))!.runs;
    expect(run).toMatchObject({ repairRounds: 2 });
    // Each repair was told its draft's violations: one each, so they tie.
    const repairs = (await getModelState()).requests
      .slice(-2)
      .map((request) => {
        const { messages } = JSON.parse(request.body) as {
          messages: Array<{ role: string; content: string }>;
        };
        const prompt = messages.find((m) => m.role === "user")!.content;
        return (JSON.parse(prompt) as { repair: { violations: unknown[] } })
          .repair.violations.length;
      });
    expect(repairs).toEqual([1, 1]);
  });

  test("T12.6-AC-03: an exhausted provider allowance offers the checked partial result", async () => {
    const linh = await startedRun("Linh Allowance", proposalTurn({ date }));
    await generatingRun(
      linh,
      late("19:30", "20:00"),
      { failure: "quotaExhausted" },
      sentinel,
    );

    await expectLimit(
      linh,
      "providerLimit",
      "Dịch vụ AI đã đạt hạn mức",
      ["19:30–20:00"],
      1,
    );
  });

  test("T12.6-AC-03: ninety active seconds on the real clock offer the available result", async () => {
    test.setTimeout(240_000);
    const linh = await startedRun("Linh Time", proposalTurn({ date }));
    // One model request may take 30 s, so the time is spent over several.
    const startedAt = Date.now();
    await generatingRun(
      linh,
      { ...late("19:30", "20:00"), hold: "first" },
      { ...menuTurn, hold: "second" },
      { ...menuTurn, hold: "third" },
      { ...menuTurn, hold: "last" },
    );
    await waitForHeldTurn("first");
    const { page } = await sessions.open(linh.account);
    await page.goto(`/plans/${linh.sessionId}/agent`);

    for (const hold of ["first", "second", "third"]) {
      await waitForHeldTurn(hold);
      await page.waitForTimeout(24_000);
      await releaseModelTurn(hold);
    }
    await waitForHeldTurn("last");
    await queueModelTurns(sentinel);
    const running = (await getPlanningSessionState(linh.sessionId))!;
    expect(running.runs[0]).toMatchObject({ state: "processing" });

    await waitForRunState(linh.sessionId, "limited/processingLimit");
    expect(Date.now() - startedAt).toBeGreaterThanOrEqual(89_000);
    const [run] = (await getPlanningSessionState(linh.sessionId))!.runs;
    expect(run!.processingMs).toBeGreaterThanOrEqual(89_000);
    const { outcome } = await snapshot(linh);
    expect(outcome.severity).toBe("error");
    // The open page receives the warning without a reload.
    await expectRedWarning(
      page,
      "Đã đạt giới hạn thời gian xử lý",
      outcome.message,
    );
    await expectCheckedDraft(page, ["19:30–20:00"], 1);
    await expectNoFurtherDispatch(linh.sessionId);
  });

  test("T12.6-AC-04: a provider failure before any checked draft keeps the editable draft", async () => {
    const linh = await startedRun("Linh Failure", proposalTurn({ date }));
    await waitForRunState(linh.sessionId, "awaiting_confirmation");
    const { page } = await sessions.open(linh.account);
    await page.goto(`/plans/${linh.sessionId}`);
    await addStopThroughPicker(page, linh.sessionId, PLACES.palace);
    const edited = (await getPlanningSessionState(linh.sessionId))!;

    await generatingRun(linh, { failure: "unavailable" }, sentinel);
    await waitForRunState(linh.sessionId, "failed/providerUnavailable");
    const failed = await snapshot(linh);
    expect(failed.resultAvailable).toBe(false);

    await page.goto(`/plans/${linh.sessionId}/agent`);
    await expectRedWarning(page, "Lượt chạy gặp lỗi", failed.outcome.message);
    // The explanation names no status, host or provider detail.
    expect(failed.outcome.message).not.toMatch(/503|agent-model|http/i);
    await expect(page.getByRole("region", { name: RESULT })).toHaveCount(0);
    await expectNoFurtherDispatch(linh.sessionId);

    await page.getByRole("link", { name: "Mở kế hoạch" }).first().click();
    await expect(page).toHaveURL(new RegExp(`/plans/${linh.sessionId}$`));
    expect(
      (await getPlanningSessionState(linh.sessionId))!.session.draft,
    ).toEqual(edited.session.draft);
    await setStopStart(page, linh.sessionId, PLACES.palace, "10:00");
  });
});
