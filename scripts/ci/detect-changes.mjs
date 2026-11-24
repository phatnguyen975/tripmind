import { appendFile, readFile } from "node:fs/promises";
import { execFileSync } from "node:child_process";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const units = ["web", "backend", "contract", "e2e"];

const allUnits = () => Object.fromEntries(units.map((unit) => [unit, true]));

export function comparisonForEvent(eventName, event) {
  if (eventName === "pull_request") {
    const base = event.pull_request?.base?.sha;
    const head = event.pull_request?.head?.sha;
    return base && head ? { base, head, mergeBase: true } : null;
  }
  if (eventName === "merge_group") {
    const base = event.merge_group?.base_sha;
    const head = event.merge_group?.head_sha;
    return base && head ? { base, head } : null;
  }
  if (eventName === "push") {
    const { before, after } = event;
    if (!after || !before || /^0+$/.test(before)) return null;
    return { base: before, head: after };
  }
  return null;
}

export function parseNameStatusZ(output) {
  const fields = output.split("\0");
  const paths = [];
  for (let i = 0; i < fields.length;) {
    const status = fields[i++];
    if (!status) continue;
    const count = /^[RC]/.test(status) ? 2 : 1;
    for (let n = 0; n < count; n++) {
      const path = fields[i++];
      if (path) paths.push(path.replaceAll("\\", "/"));
    }
  }
  return paths;
}

export function selectUnits(paths) {
  const selected = Object.fromEntries(units.map((unit) => [unit, false]));
  if (paths.length === 0) return selected;

  for (const path of paths) {
    if (
      path.startsWith(".github/workflows/") ||
      path.startsWith("scripts/ci/") ||
      [
        "AGENTS.md",
        "config.agenix.json",
        "lefthook.yml",
        ".gitattributes",
        ".gitignore",
      ].includes(path)
    )
      return allUnits();

    if (path === "package.json" || path === "package-lock.json") {
      selected.contract = true;
      selected.e2e = true;
    } else if (path.startsWith("web/")) {
      selected.web = true;
      selected.e2e = true;
    } else if (path.startsWith("backend/")) {
      selected.backend = true;
      selected.contract = true;
    } else if (
      path.startsWith("docs/contracts/") ||
      path.startsWith("tests/contract/")
    ) {
      selected.contract = true;
    } else if (
      path.startsWith("tests/e2e/") ||
      path === "playwright.config.ts"
    ) {
      selected.e2e = true;
    } else if (path.startsWith("tests/api/")) {
      // API collections are deliberately outside the current CI scope.
    } else {
      return allUnits();
    }
  }
  return selected;
}

function writeOutputs(outputFile, selected, fallback, gitleaksLogOpts) {
  const lines = [
    ...Object.entries(selected).map(([key, value]) => `${key}=${value}`),
    `fallback=${fallback}`,
    `gitleaks_log_opts=${gitleaksLogOpts}`,
  ];
  return appendFile(outputFile, `${lines.join("\n")}\n`);
}

async function main() {
  const event = JSON.parse(
    await readFile(process.env.GITHUB_EVENT_PATH, "utf8"),
  );
  const comparison = comparisonForEvent(process.env.GITHUB_EVENT_NAME, event);
  let selected;
  let fallback = false;
  let gitleaksLogOpts = "--all";
  if (!comparison) {
    selected = allUnits();
    fallback = true;
  } else {
    try {
      const args = ["diff", "--name-status", "-z", "-M"];
      if (comparison.mergeBase) args.push("--merge-base");
      args.push(comparison.base, comparison.head, "--");
      const diff = execFileSync("git", args, {
        encoding: "utf8",
        stdio: ["ignore", "pipe", "pipe"],
      });
      selected = selectUnits(parseNameStatusZ(diff));
      const rangeBase = comparison.mergeBase
        ? execFileSync(
            "git",
            ["merge-base", comparison.base, comparison.head],
            { encoding: "utf8" },
          ).trim()
        : comparison.base;
      if (
        !/^[0-9a-f]{40,64}$/i.test(rangeBase) ||
        !/^[0-9a-f]{40,64}$/i.test(comparison.head)
      ) {
        throw new Error("Event revisions are not valid Git object IDs");
      }
      gitleaksLogOpts = `${rangeBase}..${comparison.head}`;
    } catch (error) {
      console.warn(
        `Change detection unavailable; selecting all CI flows: ${error.message}`,
      );
      selected = allUnits();
      fallback = true;
      gitleaksLogOpts = "--all";
    }
  }
  await writeOutputs(
    process.env.GITHUB_OUTPUT,
    selected,
    fallback,
    gitleaksLogOpts,
  );
  console.log(JSON.stringify({ selected, fallback, gitleaksLogOpts }));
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
