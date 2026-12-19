import assert from "node:assert/strict";
import test from "node:test";
import {
  analyzeModeSession,
  evaluatePairedStudy,
} from "./paired-planning-time.mjs";

function makeEvents(startIso, saveIso, extra = []) {
  const events = [{ kind: "planning_started", createdAt: startIso }];
  events.push(...extra);
  if (saveIso) {
    events.push({ kind: "save_accepted", createdAt: saveIso });
  }
  return events;
}

function makeTenPairs({
  agentSeconds = 150,
  manualSeconds = 300,
  alternating = true,
  incompleteIndex = -1,
} = {}) {
  const baseMs = Date.parse("2026-12-19T08:00:00.000Z");
  return Array.from({ length: 10 }, (_, idx) => {
    const startIso = new Date(baseMs + idx * 3_600_000).toISOString();
    const agentSaveIso =
      idx === incompleteIndex
        ? null
        : new Date(
            baseMs + idx * 3_600_000 + agentSeconds * 1000,
          ).toISOString();
    const manualSaveIso = new Date(
      baseMs + idx * 3_600_000 + manualSeconds * 1000,
    ).toISOString();

    return {
      requestId: `r${String(idx + 1).padStart(2, "0")}`,
      firstMode: alternating ? (idx % 2 === 0 ? "agent" : "manual") : "agent",
      agent: {
        mode: "agent",
        events: makeEvents(startIso, agentSaveIso, [
          { kind: "draft_edited", createdAt: startIso },
        ]),
        failedAttempts: idx === incompleteIndex ? 1 : 0,
      },
      manual: {
        mode: "manual",
        events: makeEvents(startIso, manualSaveIso, [
          { kind: "draft_edited", createdAt: startIso },
          {
            kind: "violations_observed",
            createdAt: startIso,
            rules: ["travelGap"],
          },
          {
            kind: "save_rejected",
            createdAt: startIso,
            reason: "schedule-invalid",
          },
        ]),
        failedAttempts: 0,
      },
    };
  });
}

test("FEAT-007-T08.1.AC1: measures planning_started to first save_accepted and retains intermediates", () => {
  const session = analyzeModeSession(
    {
      mode: "manual",
      events: [
        { kind: "planning_started", createdAt: "2026-12-19T08:00:00.000Z" },
        { kind: "draft_edited", createdAt: "2026-12-19T08:01:00.000Z" },
        { kind: "inputs_changed", createdAt: "2026-12-19T08:01:30.000Z" },
        {
          kind: "violations_observed",
          createdAt: "2026-12-19T08:02:00.000Z",
          rules: ["openingHours"],
        },
        {
          kind: "save_rejected",
          createdAt: "2026-12-19T08:03:00.000Z",
          reason: "schedule-invalid",
        },
        { kind: "save_accepted", createdAt: "2026-12-19T08:05:00.000Z" },
        { kind: "save_accepted", createdAt: "2026-12-19T08:06:00.000Z" },
      ],
      failedAttempts: 1,
    },
    "manual",
  );

  assert.equal(session.valid, true);
  assert.equal(session.elapsedSeconds, 300);
  assert.equal(session.edits, 2);
  assert.equal(session.violations.length, 1);
  assert.equal(session.rejectedSaves.length, 1);
  assert.equal(session.failedAttempts, 1);
});

test("FEAT-007-T08.1.AC2: qualifies ten alternating pairs with median ratio <= 0.5 (150s / 300s = 0.5)", () => {
  const report = evaluatePairedStudy({
    pairs: makeTenPairs({ agentSeconds: 150, manualSeconds: 300 }),
  });

  assert.equal(report.qualified, true);
  assert.equal(report.complete, true);
  assert.equal(report.alternatingOrderValid, true);
  assert.equal(report.pairCount, 10);
  assert.equal(report.incompletePairs.length, 0);
  assert.equal(report.medianRatio, 0.5);
  assert.equal(report.pairs[0].ratio, 0.5);
  assert.equal(report.pairs[0].manual.violations.length, 1);
  assert.equal(report.pairs[0].manual.rejectedSaves.length, 1);
});

test("FEAT-007-T08.1.AC2: rejects non-alternating order or median > 0.5", () => {
  const nonAlternating = evaluatePairedStudy({
    pairs: makeTenPairs({ alternating: false }),
  });
  assert.equal(nonAlternating.alternatingOrderValid, false);
  assert.equal(nonAlternating.qualified, false);

  const slowAgent = evaluatePairedStudy({
    pairs: makeTenPairs({ agentSeconds: 180, manualSeconds: 300 }),
  });
  assert.equal(slowAgent.medianRatio, 0.6);
  assert.equal(slowAgent.qualified, false);
});

test("FEAT-007-T08.1.AC3: reports incomplete comparison and fails qualification when any pair lacks a valid Save", () => {
  const report = evaluatePairedStudy({
    pairs: makeTenPairs({ incompleteIndex: 4 }),
  });

  assert.equal(report.complete, false);
  assert.equal(report.qualified, false);
  assert.deepEqual(report.incompletePairs, ["r05"]);
  assert.equal(report.medianRatio, null);
  assert.equal(report.pairs[4].complete, false);
  assert.equal(report.pairs[4].agent.failedAttempts, 1);
});
