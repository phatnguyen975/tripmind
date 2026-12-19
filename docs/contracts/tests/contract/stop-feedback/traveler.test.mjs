import assert from "node:assert/strict";
import test from "node:test";
import {
  apiUrl,
  assertProblem,
  call,
  fixture,
  options,
  paths,
} from "./support.mjs";

const group = () => ({ scheduleId: fixture("GROUP_SCHEDULE_ID") });
const manual = () => ({ scheduleId: fixture("MANUAL_SCHEDULE_ID") });

function report(revision, stop, reason, extra = {}) {
  return { revision, stopId: fixture(`${stop}_STOP_ID`), reason, ...extra };
}

/** A read that is not one of the stop feedback operations. */
async function read(path, as) {
  const response = await fetch(new URL(path, apiUrl), {
    headers: { Authorization: `Bearer ${fixture(`${as}_TOKEN`)}` },
  });
  assert.equal(response.status, 200, `GET ${path}`);
  return response.json();
}

test(
  "AC-001, AC-007, AC-008: a report is recorded once and changes nothing",
  options,
  async () => {
    const freshReads = async () => ({
      schedule: await read(
        `/schedules/${fixture("MANUAL_SCHEDULE_ID")}`,
        "CREATOR",
      ),
      place: await read(`/places/${fixture("MANUAL_PLACE_ID")}`, "CREATOR"),
    });
    const before = await freshReads();

    const body = report(1, "MANUAL", "closed");
    const created = await call(paths.scheduleReports, {
      method: "POST",
      params: manual(),
      as: "CREATOR",
      body,
      status: 201,
    });
    assert.equal(created.scheduleId, fixture("MANUAL_SCHEDULE_ID"));
    assert.equal(created.mode, "manual");
    assert.equal(created.stop.stopId, body.stopId);
    assert.equal(created.stop.place.placeId, fixture("MANUAL_PLACE_ID"));

    const repeated = await call(paths.scheduleReports, {
      method: "POST",
      params: manual(),
      as: "CREATOR",
      body,
      status: 409,
    });
    assertProblem(repeated, "stop-report-duplicate");

    assert.deepEqual(await freshReads(), before);
  },
);

test(
  "AC-006: a stale revision is refused with the current one",
  options,
  async () => {
    const stale = await call(paths.scheduleReports, {
      method: "POST",
      params: group(),
      as: "FELLOW",
      body: report(1, "GROUP_OLD", "too_far"),
      status: 409,
    });
    assertProblem(stale, "stop-report-revision-stale");
    assert.equal(stale.currentRevision, 2);

    const accepted = await call(paths.scheduleReports, {
      method: "POST",
      params: group(),
      as: "FELLOW",
      body: report(2, "GROUP", "closed"),
      status: 201,
    });
    assert.equal(accepted.revision, 2);
  },
);

test(
  "AC-002, AC-003: only an eligible member may report",
  options,
  async () => {
    const post = (as, status, params = group()) =>
      call(paths.scheduleReports, {
        method: "POST",
        params,
        as,
        body: report(2, "GROUP", "wrong_price"),
        status,
      });
    for (const as of ["BUSINESS", "ADMIN", "SUSPENDED_MEMBER"]) {
      assertProblem(await post(as, 403), "access-denied");
    }
    assertProblem(await post("OUTSIDER", 404), "schedule-not-found");
    assertProblem(
      await post("CREATOR", 404, { scheduleId: fixture("DRAFT_ID") }),
      "schedule-not-found",
    );
    assertProblem(await post(null, 401), "invalid-access-token");
  },
);

test(
  "AC-005: a submission outside the four reasons is refused",
  options,
  async () => {
    const post = (body, status, contentType) =>
      call(paths.scheduleReports, {
        method: "POST",
        params: group(),
        as: "CREATOR",
        body,
        contentType,
        status,
      });
    for (const body of [
      report(2, "GROUP", "crowded"),
      report(2, "GROUP", "closed", { note: "synthetic note" }),
      { ...report(2, "GROUP", "closed"), stopId: crypto.randomUUID() },
    ]) {
      assertProblem(await post(body, 422), "invalid-input");
    }
    assertProblem(await post("{", 400), "invalid-json");
    assertProblem(
      await post("{}", 415, "text/plain"),
      "unsupported-media-type",
    );
  },
);

test(
  "AC-009, AC-010, AC-011: traveler lists are filtered, paged and scoped",
  options,
  async () => {
    const lists = [
      { path: paths.myReports, params: {} },
      { path: paths.scheduleReports, params: group() },
    ];
    for (const { path, params } of lists) {
      const list = (query, status = 200, as = "FELLOW") =>
        call(path, { params, query, as, status });

      const first = await list("limit=1");
      assert.equal(first.items.length, 1);
      assert.ok(first.nextCursor);
      const second = await list(`limit=1&cursor=${first.nextCursor}`);
      assert.ok(second.items[0].reportedAt <= first.items[0].reportedAt);
      assert.notEqual(second.items[0].reportId, first.items[0].reportId);

      const filtered = await list("reason=poor_fit");
      assert.deepEqual(
        filtered.items.map((item) => item.reason),
        ["poor_fit"],
      );
      const text = JSON.stringify([first, second, filtered]);
      assert.doesNotMatch(text, /originatingRunId|runEvidence|@example\.test/);

      for (const query of ["reason=crowded", "cursor=%21%21", "limit=0"]) {
        assertProblem(await list(query, 400), "invalid-stop-report-query");
      }
      assertProblem(await list("", 401, null), "invalid-access-token");
      for (const as of ["BUSINESS", "ADMIN", "SUSPENDED_MEMBER"]) {
        assertProblem(await list("", 403, as), "access-denied");
      }
    }

    const unknown = await call(paths.scheduleReports, {
      params: group(),
      as: "OUTSIDER",
      status: 404,
    });
    assertProblem(unknown, "schedule-not-found");
  },
);
