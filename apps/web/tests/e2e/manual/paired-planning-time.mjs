import fs from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

const THRESHOLD_MEDIAN_RATIO = 0.5;
const REQUIRED_PAIRS = 10;

function parseEventTimeMs(event) {
  const raw = event?.createdAt ?? event?.timestamp ?? event?.occurredAt;
  if (typeof raw !== "string" || raw.length === 0) {
    return null;
  }
  const ms = Date.parse(raw);
  return Number.isFinite(ms) ? ms : null;
}

/**
 * Analyze one mode session (`agent` or `manual`) using server-recorded
 * `planning_events` from `planning_started` to the first `save_accepted`.
 */
export function analyzeModeSession(session, expectedMode) {
  const events = Array.isArray(session?.events) ? session.events : [];
  const failedAttempts = Number.isInteger(session?.failedAttempts)
    ? session.failedAttempts
    : 0;

  let edits = 0;
  const violations = [];
  const rejectedSaves = [];
  let startedEvent = null;
  let firstAcceptedEvent = null;

  for (const event of events) {
    if (event?.kind === "planning_started" && startedEvent === null) {
      startedEvent = event;
    } else if (
      event?.kind === "draft_edited" ||
      event?.kind === "inputs_changed"
    ) {
      edits += 1;
    } else if (event?.kind === "violations_observed") {
      violations.push({
        at: event.createdAt ?? event.timestamp ?? event.occurredAt ?? null,
        rules: Array.isArray(event.rules) ? event.rules : [],
      });
    } else if (event?.kind === "save_rejected") {
      rejectedSaves.push({
        at: event.createdAt ?? event.timestamp ?? event.occurredAt ?? null,
        reason: event.reason ?? null,
      });
    } else if (
      event?.kind === "save_accepted" &&
      startedEvent !== null &&
      firstAcceptedEvent === null
    ) {
      firstAcceptedEvent = event;
    }
  }

  if (expectedMode && session?.mode && session.mode !== expectedMode) {
    return {
      valid: false,
      elapsedSeconds: null,
      edits,
      violations,
      rejectedSaves,
      failedAttempts,
      reason: `mode mismatch: got ${session.mode}, expected ${expectedMode}`,
    };
  }

  if (startedEvent === null) {
    return {
      valid: false,
      elapsedSeconds: null,
      edits,
      violations,
      rejectedSaves,
      failedAttempts,
      reason: "missing planning_started event",
    };
  }

  if (firstAcceptedEvent === null) {
    return {
      valid: false,
      elapsedSeconds: null,
      edits,
      violations,
      rejectedSaves,
      failedAttempts,
      reason: "missing save_accepted event",
    };
  }

  const startMs = parseEventTimeMs(startedEvent);
  const saveMs = parseEventTimeMs(firstAcceptedEvent);
  if (startMs === null || saveMs === null || saveMs < startMs) {
    return {
      valid: false,
      elapsedSeconds: null,
      edits,
      violations,
      rejectedSaves,
      failedAttempts,
      reason: "invalid server event timestamps",
    };
  }

  return {
    valid: true,
    elapsedSeconds: (saveMs - startMs) / 1000,
    edits,
    violations,
    rejectedSaves,
    failedAttempts,
    reason: null,
  };
}

function computeMedian(values) {
  const sorted = [...values].sort((a, b) => a - b);
  const mid = Math.floor(sorted.length / 2);
  if (sorted.length % 2 === 1) {
    return sorted[mid];
  }
  return (sorted[mid - 1] + sorted[mid]) / 2;
}

/**
 * Evaluate a paired Agent vs Manual planning-time study under FR-007,
 * NFR-005, and AC-014.
 */
export function evaluatePairedStudy(study) {
  const rawPairs = Array.isArray(study?.pairs) ? study.pairs : [];
  const seenRequests = new Set();
  const incompletePairs = [];
  const evaluatedPairs = [];
  let alternatingOrderValid = rawPairs.length === REQUIRED_PAIRS;
  let previousFirstMode = null;

  for (const pair of rawPairs) {
    const requestId =
      typeof pair?.requestId === "string" && pair.requestId.length > 0
        ? pair.requestId
        : null;
    if (requestId === null || seenRequests.has(requestId)) {
      alternatingOrderValid = false;
    } else {
      seenRequests.add(requestId);
    }

    const firstMode = pair?.firstMode;
    if (firstMode !== "agent" && firstMode !== "manual") {
      alternatingOrderValid = false;
    } else if (previousFirstMode !== null && firstMode === previousFirstMode) {
      alternatingOrderValid = false;
    }
    previousFirstMode = firstMode ?? null;

    const agent = analyzeModeSession(pair?.agent, "agent");
    const manual = analyzeModeSession(pair?.manual, "manual");
    const complete =
      agent.valid &&
      manual.valid &&
      manual.elapsedSeconds !== null &&
      manual.elapsedSeconds > 0;

    if (!complete) {
      incompletePairs.push(requestId ?? "(missing-request-id)");
    }

    evaluatedPairs.push({
      requestId,
      firstMode: firstMode ?? null,
      complete,
      ratio: complete ? agent.elapsedSeconds / manual.elapsedSeconds : null,
      agent,
      manual,
    });
  }

  const complete =
    rawPairs.length === REQUIRED_PAIRS && incompletePairs.length === 0;
  const medianRatio = complete
    ? computeMedian(evaluatedPairs.map((p) => p.ratio))
    : null;
  const qualified =
    complete &&
    alternatingOrderValid &&
    medianRatio !== null &&
    medianRatio <= THRESHOLD_MEDIAN_RATIO;

  return {
    qualified,
    complete,
    alternatingOrderValid,
    pairCount: rawPairs.length,
    incompletePairs,
    medianRatio,
    threshold: THRESHOLD_MEDIAN_RATIO,
    pairs: evaluatedPairs,
  };
}

function main() {
  const inputPath = process.argv[2];
  if (!inputPath) {
    console.error(
      "Usage: node apps/web/tests/e2e/manual/paired-planning-time.mjs <study.json>",
    );
    process.exit(2);
  }
  const resolved = path.resolve(inputPath);
  const study = JSON.parse(fs.readFileSync(resolved, "utf8"));
  const report = evaluatePairedStudy(study);
  console.log(JSON.stringify(report, null, 2));
  process.exit(report.qualified ? 0 : 1);
}

if (
  process.argv[1] &&
  import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href
) {
  main();
}
