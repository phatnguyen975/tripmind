import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import {
  getOpenMeteoState,
  getPlanningReleaseState,
  getPlanningScheduleState,
  getPlanningSessionState,
  readBackendLogs,
  setOpenMeteoOutage,
} from "../support/journeyHarness.js";
import {
  individualStartBody,
  outdoorPlaceInUncachedCell,
  planningApi,
  stop,
  tripDate,
} from "../support/planning.js";
import {
  apiAccessToken,
  backendLogCursor,
  seedAccount,
} from "../support/travelGroups.js";

interface Evaluation {
  saveable: boolean;
  draftRevision: number;
  inputRevision: number;
  estimateDigest: string;
  violations: Array<{ code: string }>;
  warnings: Array<{ code: string }>;
}

async function startIndividualSession(
  token: string,
  firstDate: string,
): Promise<string> {
  const started = await planningApi<{ sessionId: string }>(
    token,
    "POST",
    "/planning-sessions",
    individualStartBody(firstDate),
  );
  expect(started.status).toBe(201);
  return started.body.sessionId;
}

async function putDraft(
  token: string,
  sessionId: string,
  draftRevision: number,
  date: string,
  stops: Array<ReturnType<typeof stop>>,
) {
  return await planningApi<{ draft: { draftRevision: number } }>(
    token,
    "PUT",
    `/planning-sessions/${sessionId}/draft`,
    { draftRevision, itinerary: [{ date, stops }] },
  );
}

async function evaluate(token: string, sessionId: string) {
  const res = await planningApi<Evaluation>(
    token,
    "GET",
    `/planning-sessions/${sessionId}/evaluation`,
  );
  expect(res.status).toBe(200);
  return res.body;
}

test.describe("Manual Itineraries journey harness readiness (FEAT-004-T11.1)", () => {
  test.afterEach(async () => {
    await setOpenMeteoOutage(false);
  });

  test("T11.1-AC-01: applies migration 00009, publishes hcm-r1 and both calendars, and serves the ten planning routes", async () => {
    const state = await getPlanningReleaseState();
    expect(state.activeRelease).toBe("hcm-r1");
    expect(state.appliedMigrations).toContain(9);
    expect(state.calendars).toEqual(
      expect.arrayContaining([
        { version: "VN-2026-r1", year: 2026, active: true },
        { version: "VN-2027-r1", year: 2027, active: true },
      ]),
    );

    const id = randomUUID();
    const routes: Array<[string, string]> = [
      ["POST", "/planning-sessions"],
      ["GET", "/planning-sessions"],
      ["GET", `/planning-sessions/${id}`],
      ["PATCH", `/planning-sessions/${id}`],
      ["PUT", `/planning-sessions/${id}/draft`],
      ["GET", `/planning-sessions/${id}/evaluation`],
      ["POST", `/planning-sessions/${id}/cancellation`],
      ["POST", "/schedules"],
      ["GET", `/schedules/${id}`],
      ["GET", "/schedules"],
    ];
    for (const [method, path] of routes) {
      const res = await planningApi(null, method, path);
      expect(res.status, `${method} ${path} without a session`).toBe(401);
    }
    const unknown = await planningApi(
      null,
      "GET",
      `/planning-sessions/${id}/nothing`,
    );
    expect(unknown.status).toBe(404);
  });

  test("T11.1-AC-01: requests forecasts from the real Open-Meteo endpoint by default", async () => {
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const day = tripDate(2);
    const sessionId = await startIndividualSession(token, day);

    // p015 is outdoors in the main 0.1° cell, so evaluating it asks for a forecast.
    const edited = await putDraft(token, sessionId, 1, day, [
      stop("p015", 540, 600),
    ]);
    expect(edited.status).toBe(200);
    await evaluate(token, sessionId);

    const { requests, outage } = await getOpenMeteoState();
    expect(outage).toBe(false);
    const forwarded = requests.filter((r) => r.outcome === "forwarded");
    expect(forwarded.length).toBeGreaterThan(0);
    for (const request of requests) {
      expect(request.scheme).toBe("https");
      expect(request.host).toBe("api.open-meteo.com");
    }
    expect(forwarded.map((r) => `${r.latitude},${r.longitude}`)).toContain(
      "10.8,106.7",
    );
  });

  test("T11.1-AC-02: switches a simulated Open-Meteo outage that fails only that host, whatever earlier journeys cached", async () => {
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const day = tripDate(2);
    const sessionId = await startIndividualSession(token, day);
    const place = await outdoorPlaceInUncachedCell();
    const [latitude, longitude] = place.cell.split(",");

    // Earlier journeys of the run may have left records for this cell, so
    // only the requests made from here on count.
    const before = (await getOpenMeteoState()).requests.length;
    await setOpenMeteoOutage(true);
    expect((await getOpenMeteoState()).outage).toBe(true);

    // The API itself keeps answering: only the Open-Meteo requests fail.
    const edited = await putDraft(token, sessionId, 1, day, [
      stop(place.placeId, 540, 600),
    ]);
    expect(edited.status).toBe(200);
    const during = await evaluate(token, sessionId);
    expect(during.warnings.map((w) => w.code)).toContain("forecastUnavailable");
    const failed = (await getOpenMeteoState()).requests
      .slice(before)
      .filter((r) => r.latitude === latitude && r.longitude === longitude);
    expect(failed.length).toBeGreaterThan(0);
    expect(failed.every((r) => r.outcome === "outage" && r.status === 0)).toBe(
      true,
    );

    await setOpenMeteoOutage(false);
    expect((await getOpenMeteoState()).outage).toBe(false);
    await evaluate(token, sessionId);
    const last = (await getOpenMeteoState()).requests
      .filter((r) => r.latitude === latitude && r.longitude === longitude)
      .at(-1);
    // A failure is never cached, so the next evaluation asks the provider again.
    expect(last?.outcome).toBe("forwarded");
  });

  test("T11.1-AC-03: returns persisted planning state and ordered planning events, and the log endpoint stays available", async () => {
    const linh = await seedAccount("Linh");
    const token = await apiAccessToken(linh);
    const day = tripDate(2);
    const sessionId = await startIndividualSession(token, day);

    const opened = await getPlanningSessionState(sessionId);
    expect(opened?.session).toMatchObject({
      sessionId,
      creatorId: linh.accountId,
      groupId: null,
      mode: "manual",
      state: "open",
    });
    expect(opened?.scheduleCount).toBe(0);
    expect(opened?.saveRequestCount).toBe(0);
    expect(opened?.events.map((e) => e.kind)).toEqual(["planning_started"]);

    // p001 is an indoor museum open every day from 07:30.
    const edited = await putDraft(token, sessionId, 1, day, [
      stop("p001", 540, 600),
    ]);
    expect(edited.status).toBe(200);
    const reviewed = await evaluate(token, sessionId);
    expect(reviewed.saveable, JSON.stringify(reviewed.violations)).toBe(true);

    const saveKey = `ready-${randomUUID()}`;
    const body = {
      sessionId,
      inputRevision: reviewed.inputRevision,
      draftRevision: reviewed.draftRevision,
      estimateDigest: reviewed.estimateDigest,
    };
    const saved = await planningApi<{ scheduleId: string }>(
      token,
      "POST",
      "/schedules",
      body,
      { "Idempotency-Key": saveKey },
    );
    expect(saved.status).toBe(201);
    const replay = await planningApi<{ scheduleId: string }>(
      token,
      "POST",
      "/schedules",
      body,
      { "Idempotency-Key": saveKey },
    );
    expect(replay.status).toBe(200);
    expect(replay.body.scheduleId).toBe(saved.body.scheduleId);

    const cursor = await backendLogCursor();
    const state = await getPlanningSessionState(sessionId);
    const byScheduleState = await getPlanningScheduleState(
      saved.body.scheduleId,
    );
    expect(await backendLogCursor()).toBe(cursor);

    expect(state?.session.state).toBe("saved");
    expect(state?.scheduleCount).toBe(1);
    expect(state?.saveRequestCount).toBe(1);
    expect(state?.schedules).toHaveLength(1);
    const schedule = state?.schedules[0];
    expect(schedule).toMatchObject({
      scheduleId: saved.body.scheduleId,
      creatorId: linh.accountId,
      groupId: null,
      mode: "manual",
      currentRevisionNo: 1,
    });
    const revision = schedule?.revisions[0];
    expect(revision).toMatchObject({
      revisionNo: 1,
      acceptedBy: linh.accountId,
      releaseVersion: "hcm-r1",
      originPlaceId: "p017",
      startDate: day,
      budgetVnd: 1_000_000,
    });
    expect(revision?.participants).toEqual([
      {
        accountId: linh.accountId,
        personalCapVnd: null,
        estimatedSpendVnd: expect.any(Number),
      },
    ]);
    expect(revision?.stops.map((s) => s.placeId)).toEqual(["p001"]);
    expect(byScheduleState).toEqual(state);

    const events = state?.events ?? [];
    expect(events.map((e) => e.sequenceNo)).toEqual(
      events.map((_, index) => index + 1),
    );
    expect(events[0]?.kind).toBe("planning_started");
    expect(events.at(-1)?.kind).toBe("save_accepted");
    expect(events.map((e) => e.kind)).toContain("draft_edited");
    expect(events.filter((e) => e.kind === "save_accepted")).toHaveLength(1);
    const times = events.map((e) => Date.parse(e.occurredAt));
    expect(times.every((t) => !Number.isNaN(t))).toBe(true);
    expect(times).toEqual([...times].sort((a, b) => a - b));

    expect(await getPlanningSessionState(randomUUID())).toBeNull();
    expect(await getPlanningScheduleState(randomUUID())).toBeNull();

    const logs = await readBackendLogs();
    expect(logs).not.toContain(linh.password);
    expect(logs).not.toContain(token);
    expect(logs).not.toContain(linh.email);
  });
});
