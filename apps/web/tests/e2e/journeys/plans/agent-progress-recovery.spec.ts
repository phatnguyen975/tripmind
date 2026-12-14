import { randomUUID } from "node:crypto";
import { expect, test, type Page, type Response } from "@playwright/test";
import {
  draftTurn,
  endRunClaim,
  FREE_PLACES,
  getModelState,
  issueExpiringAccessToken,
  proposalTurn,
  queueModelTurns,
  releaseModelTurn,
  resetModel,
  restartApi,
  toolRoundTurn,
  waitForHeldTurn,
  waitForRunState,
  type ModelTurn,
} from "../support/agentHarness.js";
import {
  getJourneyEnv,
  getPlanningSessionState,
} from "../support/journeyHarness.js";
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
const PAUSED =
  "Cập nhật trực tiếp đang tạm dừng. Đang hiển thị trạng thái đã lưu gần nhất.";
const EVENTS = "**/agent-runs/*/events";

/** Starts an individual Agent run of a new member over HTTP. */
async function startedRun(name: string, ...turns: ModelTurn[]) {
  const account = await seedAccount(name);
  const token = await apiAccessToken(account);
  const started = await planningApi<{ sessionId: string }>(
    token,
    "POST",
    "/planning-sessions",
    { ...individualStartBody(date), mode: "agent" },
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
  return { account, token, sessionId, runId: run.body.runId };
}

/** Takes a run to its proposal and confirms it, so it generates with the turns. */
async function generatingRun(name: string, ...turns: ModelTurn[]) {
  const started = await startedRun(
    name,
    toolRoundTurn(["traveler-1"]),
    proposalTurn({ date }),
  );
  await waitForRunState(started.sessionId, "awaiting_confirmation");
  await queueModelTurns(...turns);
  const confirmed = await planningApi(
    started.token,
    "POST",
    `/planning-sessions/${started.sessionId}/agent-runs/${started.runId}/confirmation`,
    { selectionRevision: 1 },
  );
  expect(confirmed.status).toBe(202);
  return started;
}

/** The session's only run, as stored. */
async function onlyRun(sessionId: string) {
  const { runs } = (await getPlanningSessionState(sessionId))!;
  expect(runs).toHaveLength(1);
  return runs[0]!;
}

const shown = (page: Page, text: string) =>
  page.getByRole("main").getByText(text, { exact: true });

/** The run page shows the checked result of a finished generation. */
async function expectResult(page: Page) {
  // A polled read can be 30 seconds away.
  await expect(shown(page, "Đã kiểm tra: hợp lệ")).toBeVisible({
    timeout: 45_000,
  });
  await expect(shown(page, "Đã hoàn tất")).toBeVisible();
  await expect(page.getByText(PAUSED)).toBeHidden();
}

const isStream = (response: Response) =>
  response.url().endsWith("/events") && response.request().method() === "GET";

/** Every answer of the run's progress stream that the page receives. */
function watchStreams(page: Page) {
  const streams: Array<{ status: number; authorization: string }> = [];
  page.on("response", (response) => {
    if (!isStream(response)) return;
    streams.push({
      status: response.status(),
      authorization: response.request().headers().authorization ?? "",
    });
  });
  return streams;
}

/**
 * Follows the run's stream outside the browser, so the moment the server closes
 * it and whatever it sent before that are observed directly.
 */
async function openStream(token: string, path: string) {
  const response = await fetch(`${getJourneyEnv().apiUrl}${path}`, {
    headers: {
      Accept: "text/event-stream",
      Authorization: `Bearer ${token}`,
    },
    signal: AbortSignal.timeout(60_000),
  });
  expect(response.status).toBe(200);
  const reader = response.body!.getReader();
  const decoder = new TextDecoder();
  let text = "";
  let closed = false;
  const ended = (async () => {
    for (;;) {
      const { done, value } = await reader.read();
      if (done) break;
      text += decoder.decode(value, { stream: true });
    }
    closed = true;
  })();
  // A test that fails before awaiting the end must not leave a rejection.
  ended.catch(() => {});
  return {
    ended,
    isClosed: () => closed,
    events: () => text.match(/^event: progress$/gm)?.length ?? 0,
  };
}

test.describe("Agent progress recovery and access loss (FEAT-006-T12.4)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await sessions.closeAll();
  });

  test("T12.4-AC-01: without a stream, Linh reloads to the saved progress and polls the same run to its result", async () => {
    test.slow();
    const linh = await generatingRun(
      "Linh Stream",
      { text: "not a schedule", hold: "first-draft" },
      { ...draftTurn(date), hold: "repair" },
    );
    await waitForHeldTurn("first-draft");
    const { page } = await sessions.open(linh.account);
    const streams = watchStreams(page);
    await page.goto(`/plans/${linh.sessionId}/agent`);
    await expect(shown(page, "Đang tạo lịch trình")).toBeVisible();
    await expect.poll(() => streams.map((s) => s.status)).toContain(200);

    // The reload cuts the open stream, and no later one gets through.
    let attempts = 0;
    let starts = 0;
    page.on("request", (request) => {
      if (
        request.method() === "POST" &&
        request.url().endsWith("/agent-runs")
      ) {
        starts += 1;
      }
    });
    await page.route(EVENTS, (route) => {
      attempts += 1;
      return route.abort();
    });
    const live = streams.length;
    await page.reload();
    await expect(page.getByText(PAUSED)).toBeVisible();
    await expect(shown(page, "Đang tạo lịch trình")).toBeVisible();
    await expect.poll(() => attempts).toBeGreaterThanOrEqual(3);

    // Progress saved while there is no stream is what a reload shows.
    await releaseModelTurn("first-draft");
    await waitForHeldTurn("repair");
    await page.reload();
    await expect(shown(page, "Đang điều chỉnh lịch")).toBeVisible();
    await expect(page.getByText(PAUSED)).toBeVisible();

    // Polling alone reaches the result, on the same page.
    await releaseModelTurn("repair");
    await expectResult(page);

    expect(streams).toHaveLength(live);
    expect(starts).toBe(0);
    expect(await onlyRun(linh.sessionId)).toMatchObject({
      runId: linh.runId,
      state: "completed",
      repairRounds: 1,
    });
    expect((await getModelState()).requests).toHaveLength(4);
  });

  test("T12.4-AC-02: Linh's access token expires while she watches, and the same run resumes after renewal", async () => {
    test.slow();
    const linh = await startedRun(
      "Linh Expiry",
      toolRoundTurn(["traveler-1"]),
      { ...proposalTurn({ date }), hold: "watched" },
    );
    await waitForHeldTurn("watched");
    const held = await onlyRun(linh.sessionId);
    expect(held.toolAttempts).toBe(3);

    const { page } = await sessions.open(linh.account);
    // The page restores its session with a token that soon expires, so the
    // server's own expiry check ends it.
    let expiring = "";
    await page.route(
      "**/accounts/session/renewal",
      async (route) => {
        const response = await route.fetch();
        expiring = await issueExpiringAccessToken(linh.account.accountId, 15);
        await route.fulfill({
          response,
          json: { ...(await response.json()), accessToken: expiring },
        });
      },
      { times: 1 },
    );
    const streams = watchStreams(page);
    const refusals: string[] = [];
    let renewals = 0;
    page.on("response", (response) => {
      if (response.status() === 401) refusals.push(response.url());
      if (
        response.url().endsWith("/accounts/session/renewal") &&
        response.status() === 200
      ) {
        renewals += 1;
      }
    });

    await page.goto(`/plans/${linh.sessionId}/agent`);
    await expect(shown(page, "Đang tìm địa điểm")).toBeVisible();
    await expect.poll(() => streams.length).toBe(1);
    expect(streams[0]).toEqual({
      status: 200,
      authorization: `Bearer ${expiring}`,
    });
    expect(refusals).toEqual([]);

    // The stream closes at the first check after expiry, the reread is refused,
    // and a renewed token opens the run's stream again.
    await expect
      .poll(
        () =>
          streams.filter(
            (s) => s.status === 200 && s.authorization !== `Bearer ${expiring}`,
          ).length,
        { timeout: 45_000 },
      )
      .toBeGreaterThan(0);
    expect(refusals.some((url) => url.includes(`/${linh.runId}`))).toBe(true);
    // The restore and one renewal after the refusal.
    expect(renewals).toBe(2);
    await expect(page).toHaveURL(new RegExp(`/plans/${linh.sessionId}/agent$`));
    await expect(shown(page, "Đang tìm địa điểm")).toBeVisible();
    await expect(page.getByText(PAUSED)).toBeHidden();

    await releaseModelTurn("watched");
    await expect(
      page
        .getByRole("list", { name: "Địa điểm đề xuất" })
        .locator(":scope > li"),
    ).toHaveCount(FREE_PLACES.length);
    expect(await onlyRun(linh.sessionId)).toMatchObject({
      runId: linh.runId,
      state: "awaiting_confirmation",
      toolAttempts: 3,
    });
  });

  test("T12.4-AC-03: after an API restart the held generation resumes on the same run and shows its result", async () => {
    test.slow();
    const linh = await generatingRun(
      "Linh Restart",
      { ...draftTurn(date), hold: "before-restart" },
      draftTurn(date),
    );
    await waitForHeldTurn("before-restart");
    const { page } = await sessions.open(linh.account);
    const streams = watchStreams(page);
    await page.goto(`/plans/${linh.sessionId}/agent`);
    await expect(shown(page, "Đang tạo lịch trình")).toBeVisible();
    await expect.poll(() => streams.map((s) => s.status)).toContain(200);
    const held = await onlyRun(linh.sessionId);
    expect(held).toMatchObject({
      runId: linh.runId,
      stage: "generation",
      toolAttempts: 3,
    });

    await restartApi();
    await endRunClaim(linh.runId);

    await waitForRunState(linh.sessionId, "completed");
    // The page was not reloaded: it recovered on its own.
    await expectResult(page);
    const done = await onlyRun(linh.sessionId);
    // The three attempts counted before the restart, then the generated
    // schedule's two checks. A count reset by the restart would read two.
    expect(done).toMatchObject({
      runId: linh.runId,
      toolAttempts: held.toolAttempts + 2,
    });
    expect(done.processingMs).toBeGreaterThanOrEqual(held.processingMs);
    const { held: stillHeld, requests } = await getModelState();
    // The held request ended with the restarted handler and was made again.
    expect(stillHeld).toEqual([]);
    expect(requests.map((r) => r.stage).slice(-2)).toEqual(["draft", "draft"]);
  });

  test("T12.4-AC-04: suspending Linh closes the open stream and refuses the run to her", async () => {
    test.slow();
    const admin = await seedAccount("An Admin", "admin");
    const adminToken = await apiAccessToken(admin);
    const linh = await startedRun(
      "Linh Suspended",
      toolRoundTurn(["traveler-1"]),
      { ...proposalTurn({ date }), hold: "suspended" },
    );
    await waitForHeldTurn("suspended");
    const sessionPath = `/planning-sessions/${linh.sessionId}`;
    const runPath = `${sessionPath}/agent-runs/${linh.runId}`;

    const { page } = await sessions.open(linh.account);
    const streams = watchStreams(page);
    await page.goto(`/plans/${linh.sessionId}/agent`);
    await expect(shown(page, "Đang tìm địa điểm")).toBeVisible();
    await expect.poll(() => streams.map((s) => s.status)).toEqual([200]);
    const stream = await openStream(linh.token, `${runPath}/events`);
    await expect.poll(stream.events).toBe(1);
    expect(stream.isClosed()).toBe(false);
    const before = (await getPlanningSessionState(linh.sessionId))!;

    const suspended = await planningApi<{ status: string }>(
      adminToken,
      "POST",
      `/admin/accounts/${linh.account.accountId}/suspension`,
      { reason: "Repeated spam reports verified by moderation" },
    );
    expect(suspended.status).toBe(200);

    // No server may close or reclaim a suspended member's run, so its claim
    // would hold one of the two processing slots from later journeys until the
    // lease ends, whether or not the checks below pass.
    try {
      // The next access check is at most one heartbeat interval of 10 s away.
      await expect.poll(stream.isClosed, { timeout: 15_000 }).toBe(true);
      await stream.ended;
      expect(stream.events()).toBe(1);
      // The browser's renewal is refused too, so the page hides the run.
      await expect(
        page.getByRole("heading", { name: "Hãy đăng nhập để lập kế hoạch" }),
      ).toBeVisible({ timeout: 30_000 });
      await expect(shown(page, "Đang tìm địa điểm")).toBeHidden();
      expect(streams).toHaveLength(1);

      const requests: Array<[string, string, unknown?]> = [
        ["GET", sessionPath],
        ["GET", runPath],
        ["GET", `${runPath}/events`],
        ["GET", `${runPath}/proposal`],
        ["GET", `${runPath}/result`],
        [
          "PUT",
          `${runPath}/selection`,
          { selectionRevision: 1, pinnedPlaceIds: [], removedPlaceIds: [] },
        ],
        ["POST", `${runPath}/confirmation`, { selectionRevision: 1 }],
        ["POST", `${sessionPath}/agent-runs`, { inputRevision: 1 }],
        ["POST", `${sessionPath}/cancellation`],
      ];
      for (const [method, path, body] of requests) {
        const refused = await planningApi<{ type: string }>(
          linh.token,
          method,
          path,
          body,
          { "Idempotency-Key": randomUUID() },
        );
        expect(refused.status, `${method} ${path}`).toBe(401);
        expect(refused.body.type, `${method} ${path}`).toBe(
          "urn:tripmind:problem:invalid-access-token",
        );
      }

      const after = (await getPlanningSessionState(linh.sessionId))!;
      expect(after.runs).toEqual(before.runs);
      expect(after.session).toEqual(before.session);
    } finally {
      // A claim that is already gone must not hide the failure above.
      await endRunClaim(linh.runId).catch(() => {});
    }
  });
});
