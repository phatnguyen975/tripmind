import { appendFile, readFile } from "node:fs/promises";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const units = ["web", "backend", "contract", "e2e", "data", "holidays"];
const allUnits = () => Object.fromEntries(units.map((unit) => [unit, true]));
const objectId = /^(?:[0-9a-f]{40}|[0-9a-f]{64})$/i;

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

// Local checks follow folder ownership. CI additionally checks consumers of
// shared inputs and uses a full run when a path has no known owner.
export function selectUnits(paths, { local = false } = {}) {
  const selected = Object.fromEntries(units.map((unit) => [unit, false]));
  for (const path of paths) {
    if (path === "apps/web/README.md") continue;
    if (path.startsWith("apps/web/")) {
      selected.web = true;
      if (!local) selected.e2e = true;
    } else if (path === "apps/backend/README.md") {
      continue;
    } else if (path.startsWith("apps/backend/")) {
      selected.backend = true;
      if (!local) selected.contract = true;
    } else if (path.startsWith("docs/contracts/")) {
      selected.contract = true;
    } else if (path.startsWith("data/")) {
      selected.data = true;
      // Backend tests read the calendars, checked releases and review inputs.
      if (
        !local &&
        /^data\/(?:vn-public-holidays|checked-data|release-inputs)\/[^/]+\/[^/]+\.json$/.test(
          path,
        )
      ) {
        selected.backend = true;
      }
    } else if (path.startsWith("scripts/holidays/")) {
      selected.holidays = true;
    } else if (
      // Backend tests pin the evaluation inputs and replay the retained run.
      !local &&
      /^tests\/evaluation\/(?:dev-data|dev-run|project-set|travel-eval)\//.test(
        path,
      ) &&
      !path.endsWith(".md")
    ) {
      selected.backend = true;
    } else if (local) {
      continue;
    } else if (path === ".github/workflows/ci-tools.yml") {
      selected.data = true;
      selected.holidays = true;
    } else if (
      /^\.github\/workflows\/ci-(web|backend|contract|e2e)\.yml$/.test(path)
    ) {
      selected[path.slice(".github/workflows/ci-".length, -".yml".length)] =
        true;
    } else if (
      [
        ".github/workflows/agenix-artifacts.yml",
        ".github/workflows/ci-security.yml",
        ".gitleaks.toml",
        "AGENTS.md",
        "CLAUDE.md",
        "LICENSE",
        "README.md",
        "config.agenix.json",
        "environment.agenix.json",
        "lefthook.yml",
      ].includes(path) ||
      /^docs\/(?:blueprint\/|features\/|PRD\.md$|PROPOSAL\.md$)/.test(path) ||
      path.startsWith("tests/evaluation/")
    ) {
      continue;
    } else {
      return allUnits();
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
