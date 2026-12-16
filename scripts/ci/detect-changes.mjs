import { appendFile, readFile } from "node:fs/promises";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const units = ["web", "backend", "contract", "e2e", "data", "holidays"];
const allUnits = () => Object.fromEntries(units.map((unit) => [unit, true]));
const objectId = /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/i;

// Shared CI orchestration files whose changes affect every unit in CI.
const fullCiTriggers = new Set([
  ".github/workflows/ci-orchestration.yml",
  "scripts/ci/detect-changes.mjs",
]);

// Individual reusable workflow files map directly to the units they verify.
const workflowUnits = new Map([
  [".github/workflows/ci-web.yml", ["web"]],
  [".github/workflows/ci-backend.yml", ["backend"]],
  [".github/workflows/ci-contract.yml", ["contract"]],
  [".github/workflows/ci-e2e.yml", ["e2e"]],
  [".github/workflows/ci-tools.yml", ["data", "holidays"]],
]);

const backendDataInputPattern =
  /^data\/(?:vn-public-holidays|checked-data|release-inputs)\/[^/]+\/[^/]+\.json$/;
const backendEvaluationInputPattern =
  /^tests\/evaluation\/(?:dev-data|dev-run|project-set|travel-eval)\//;

export function comparisonForEvent(eventName, event, candidate) {
  if (eventName === "pull_request")
    return [event.pull_request?.base?.sha, candidate];
  if (eventName === "merge_group")
    return [event.merge_group?.base_sha, event.merge_group?.head_sha];
  if (eventName === "push") return [event.before, event.after];
  return [];
}

export function git(...args) {
  return execFileSync("git", args, {
    encoding: "utf8",
    stdio: ["ignore", "pipe", "pipe"],
  });
}

export function changedPaths(base, head) {
  // Disabling rename detection emits both paths of a rename as delete/add.
  return git("diff", "--name-only", "-z", "--no-renames", base, head, "--")
    .split("\0")
    .filter(Boolean);
}

// Local checks follow folder ownership. CI additionally checks cross-unit
// consumers and runs all units only when shared CI orchestration files change.
// Unowned paths (root files, docs, notes, etc.) are ignored by default.
export function selectUnits(paths, { local = false } = {}) {
  const selected = Object.fromEntries(units.map((unit) => [unit, false]));
  const enable = (...names) => {
    for (const name of names) selected[name] = true;
  };

  for (const path of paths) {
    if (!local && fullCiTriggers.has(path)) {
      return allUnits();
    }

    if (/\.md$/i.test(path)) {
      continue;
    }

    if (!local && workflowUnits.has(path)) {
      enable(...workflowUnits.get(path));
      continue;
    }

    if (path.startsWith("apps/web/")) {
      enable("web");
      if (!local) enable("e2e");
    } else if (path.startsWith("apps/backend/")) {
      enable("backend");
      if (!local) enable("contract");
    } else if (path.startsWith("docs/contracts/")) {
      enable("contract");
    } else if (path.startsWith("data/")) {
      enable("data");
      // Backend tests read the calendars, checked releases and review inputs.
      if (!local && backendDataInputPattern.test(path)) {
        enable("backend");
      }
    } else if (path.startsWith("scripts/holidays/")) {
      enable("holidays");
    } else if (!local && backendEvaluationInputPattern.test(path)) {
      // Backend tests pin the evaluation inputs and replay the retained run.
      enable("backend");
    }
  }

  return selected;
}

export function selectForComparison([base, head], readPaths = changedPaths) {
  if (
    objectId.test(base) &&
    objectId.test(head) &&
    !/^0+$/.test(base) &&
    !/^0+$/.test(head)
  ) {
    try {
      return {
        selected: selectUnits(readPaths(base, head)),
        gitleaksLogOpts: `${base}..${head}`,
      };
    } catch (error) {
      console.warn(`Change detection unavailable: ${error.message}`);
    }
  }
  // Include detached HEAD in addition to ref history when there is no range.
  return { selected: allUnits(), gitleaksLogOpts: "--all HEAD" };
}

async function main() {
  const event = JSON.parse(
    await readFile(process.env.GITHUB_EVENT_PATH, "utf8"),
  );
  const comparison = comparisonForEvent(
    process.env.GITHUB_EVENT_NAME,
    event,
    process.env.GITHUB_SHA,
  );
  const { selected, gitleaksLogOpts } = selectForComparison(comparison);
  const lines = [
    ...Object.entries(selected).map(([key, value]) => `${key}=${value}`),
    `gitleaks_log_opts=${gitleaksLogOpts}`,
  ];
  await appendFile(process.env.GITHUB_OUTPUT, `${lines.join("\n")}\n`);
  console.log(JSON.stringify({ selected, gitleaksLogOpts }));
}

if (
  process.argv[1] &&
  fileURLToPath(import.meta.url) === resolve(process.argv[1])
) {
  main().catch((error) => {
    console.error(error);
    process.exitCode = 1;
  });
}
