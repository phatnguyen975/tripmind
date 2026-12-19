import assert from "node:assert/strict";
import test from "node:test";
import { assertProblem, call, fixture, options, paths } from "./support.mjs";

const detail = (reportId, as = "ADMIN", status = 200) =>
  call(paths.adminReport, { params: { reportId }, as, status });

const queue = (query, as = "ADMIN", status = 200) =>
  call(paths.adminReports, { query, as, status });

test(
  "AC-012: an agent report carries its run's sanitized evidence",
  options,
  async () => {
    const runId = fixture("RUN_ID");
    const listed = await queue(`mode=agent&runId=${runId}`);
    const reportId = fixture("GROUP_REPORT_ID");
    assert.ok(listed.items.some((item) => item.reportId === reportId));

    const report = await detail(reportId);
    assert.equal(report.revision, 2);
    const evidence = report.runEvidence;
    assert.equal(evidence.runId, runId);
    assert.equal(evidence.repairRoundsUsed, 1);
    assert.equal(evidence.repairs.length, 1);
    assert.ok(evidence.toolCalls.some((call) => call.tool === "validate_plan"));
    assert.deepEqual(
      evidence.blockedViolations.map((violation) => violation.code),
      ["outdoorRain"],
    );

    const text = JSON.stringify([listed, report]);
    for (const hidden of ["@example.test", fixture("PROMPT_SENTINEL")]) {
      assert.ok(
        !text.includes(hidden),
        "a hidden value is in an admin response",
      );
    }
    for (const cap of fixture("CAPS").split(",")) {
      assert.doesNotMatch(text, new RegExp(`[:\\[,"]${cap}[,}\\]"]`));
    }
  },
);

test("AC-013: a manual report has no run evidence", options, async () => {
  const past = fixture("PAST_SCHEDULE_ID");
  await call(paths.scheduleReports, {
    method: "POST",
    params: { scheduleId: past },
    as: "CREATOR",
    body: { revision: 1, stopId: fixture("PAST_STOP_ID"), reason: "too_far" },
    status: 201,
  });
  const listed = await queue(`mode=manual&scheduleId=${past}&reason=too_far`);
  assert.equal(listed.items.length, 1);
  assert.equal(listed.items[0].originatingRunId, null);

  const report = await detail(listed.items[0].reportId);
  assert.equal(report.runEvidence, null);
});

test(
  "AC-010: a malformed administrator filter is refused",
  options,
  async () => {
    for (const query of ["mode=hybrid", "runId=not-a-run"]) {
      assertProblem(
        await queue(query, "ADMIN", 400),
        "invalid-stop-report-query",
      );
    }
  },
);

test(
  "AC-014: only an active administrator may read the queue",
  options,
  async () => {
    const reportId = fixture("GROUP_REPORT_ID");
    for (const as of ["CREATOR", "BUSINESS", "SUSPENDED_ADMIN"]) {
      assertProblem(await queue("", as, 403), "access-denied");
      assertProblem(await detail(reportId, as, 403), "access-denied");
    }
    assertProblem(await queue("", null, 401), "invalid-access-token");
    assertProblem(await detail(reportId, null, 401), "invalid-access-token");
    assertProblem(
      await detail(crypto.randomUUID(), "ADMIN", 404),
      "stop-report-not-found",
    );
  },
);
