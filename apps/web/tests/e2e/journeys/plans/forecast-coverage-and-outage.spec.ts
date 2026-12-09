import { expect, test } from "@playwright/test";
import {
  getOpenMeteoState,
  getPlanningScheduleState,
  getPlanningSessionState,
  setOpenMeteoOutage,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  reviewPanel,
  saveScheduleFromPlanner,
  setStopStart,
  stopCard,
  startPlanThroughForm,
} from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  apiAccessToken,
  MemberSessions,
  readBackendLogsSince,
  backendLogCursor,
  seedAccount,
} from "../support/travelGroups.js";

interface Evaluation {
  warnings: Array<{ code: string; stopId?: string; message: string }>;
}

/** The main 0.1° forecast cell, where the starting point and p015 lie. */
const MAIN_CELL = ["10.8", "106.7"] as const;

test.describe("Forecast coverage and the provider outage warning (FEAT-004-T11.5)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await setOpenMeteoOutage(false);
    await sessions.closeAll();
  });

  test("T11.5-AC-01: an outdoor in-horizon stop is evaluated with forecast coverage against the real endpoint", async () => {
    const linh = await seedAccount("Linh");
    const { page } = await sessions.open(linh);
    const token = await apiAccessToken(linh);
    const sessionId = await startPlanThroughForm(page, { date: tripDate(2) });

    // The cathedral is outdoors in the main forecast cell and open 08:00–11:00.
    await addStopThroughPicker(page, sessionId, PLACES.cathedral);
    await setStopStart(page, sessionId, PLACES.cathedral, "09:00");

    const evaluation = await planningApi<Evaluation>(
      token,
      "GET",
      `/planning-sessions/${sessionId}/evaluation`,
    );
    expect(evaluation.status).toBe(200);
    // Whatever the rain result, the forecast covers the stop.
    expect(evaluation.body.warnings.map((w) => w.code)).not.toContain(
      "forecastUnavailable",
    );
    // The page shows exactly the warnings the evaluation carries.
    await expect(
      reviewPanel(page).locator('[data-tone="warning"]'),
    ).toHaveCount(evaluation.body.warnings.length);

    // The forecast came from the real endpoint. The backend keeps a
    // successful forecast for 60 minutes, so an earlier journey of the run may
    // have fetched this cell: the log of the whole run is what counts.
    const state = await getOpenMeteoState();
    expect(state.outage).toBe(false);
    expect(state.cachedCells).toContain(MAIN_CELL.join(","));
    const forecasts = state.requests.filter(
      (r) => r.latitude === MAIN_CELL[0] && r.longitude === MAIN_CELL[1],
    );
    expect(forecasts.length).toBeGreaterThan(0);
    for (const request of forecasts) {
      expect(request).toMatchObject({
        scheme: "https",
        host: "api.open-meteo.com",
        outcome: "forwarded",
        status: 200,
      });
    }
  });

  test("T11.5-AC-02: under a provider outage Linh's valid draft is saved with the forecast unavailable warning", async () => {
    const linh = await seedAccount("Linh");
    const { page } = await sessions.open(linh);
    const token = await apiAccessToken(linh);
    const sessionId = await startPlanThroughForm(page, { date: tripDate(2) });

    // Earlier journeys of the run may have cached a forecast cell; the outage
    // only reaches a cell the backend has not fetched.
    const { cachedCells } = await getOpenMeteoState();
    const place = [PLACES.starlightBridge, PLACES.buuLong].find(
      (candidate) =>
        !cachedCells.includes(
          candidate.id === "p024" ? "10.7,106.7" : "10.9,106.8",
        ),
    );
    if (!place) throw new Error("Both outage cells are cached in this run.");
    const [latitude, longitude] = (
      place.id === "p024" ? "10.7,106.7" : "10.9,106.8"
    ).split(",");

    const before = (await getOpenMeteoState()).requests.length;
    await setOpenMeteoOutage(true);
    await addStopThroughPicker(page, sessionId, place);
    await setStopStart(page, sessionId, place, "10:00");

    // The draft is valid: no problems, only the warning, and Save is open.
    const review = reviewPanel(page);
    await expect(review.getByText("Không có vấn đề nào")).toBeVisible();
    const evaluation = await planningApi<Evaluation>(
      token,
      "GET",
      `/planning-sessions/${sessionId}/evaluation`,
    );
    const warning = evaluation.body.warnings.find(
      (w) => w.code === "forecastUnavailable",
    );
    expect(warning, JSON.stringify(evaluation.body.warnings)).toBeDefined();
    expect(warning?.message).not.toBe("");
    await expect(
      review.getByRole("heading", { level: 3, name: /cảnh báo$/ }),
    ).toBeVisible();
    await expect(
      stopCard(page, place).locator('[data-tone="warning"]'),
    ).toContainText(warning?.message ?? "");

    // The backend asked the provider for this cell and the outage failed it.
    const requests = (await getOpenMeteoState()).requests
      .slice(before)
      .filter((r) => r.latitude === latitude && r.longitude === longitude);
    expect(requests.length).toBeGreaterThan(0);
    expect(requests.every((r) => r.outcome === "outage")).toBe(true);

    const cursor = await backendLogCursor();
    const scheduleId = await saveScheduleFromPlanner(page);
    expect(await readBackendLogsSince(cursor)).not.toContain(linh.email);

    // The saved schedule shows the warning, on the stop it concerns.
    const warnings = page.getByRole("region", { name: "Cảnh báo khi lưu" });
    await expect(warnings).toContainText(warning?.message ?? "");
    await expect(
      page
        .locator('ol[aria-label^="Ngày"] > li')
        .filter({ hasText: place.name }),
    ).toContainText(warning?.message ?? "");

    // Persisted: one schedule, its warning bound to the stop.
    const session = await getPlanningSessionState(sessionId);
    const draft = session?.session.draft as {
      itinerary: Array<{ stops: Array<{ stopId: string; placeId: string }> }>;
    };
    const stopId = draft.itinerary
      .flatMap((day) => day.stops)
      .find((stop) => stop.placeId === place.id)?.stopId;
    const saved = await getPlanningScheduleState(scheduleId);
    expect(saved?.scheduleCount).toBe(1);
    const stored = saved?.schedules[0]?.revisions[0]?.warnings ?? [];
    expect(stored).toContainEqual(
      expect.objectContaining({ code: "forecastUnavailable", stopId }),
    );

    // Switching the outage off leaves the provider reachable again.
    await setOpenMeteoOutage(false);
    expect((await getOpenMeteoState()).outage).toBe(false);
  });
});
