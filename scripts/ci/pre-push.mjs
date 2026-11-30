import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { changedPaths, git, selectUnits } from "./detect-changes.mjs";

export function pathsForPush(
  input,
  readPaths = changedPaths,
  branchBase = defaultBranchBase,
) {
  const paths = new Set();
  for (const line of input.trim().split(/\r?\n/).filter(Boolean)) {
    const [, head, remoteRef, remoteHead] = line.split(/\s+/);
    if (!remoteRef.startsWith("refs/heads/") || /^0+$/.test(head)) continue;
    const base = /^0+$/.test(remoteHead) ? branchBase(head) : remoteHead;
    for (const path of readPaths(base, head)) paths.add(path);
  }
  return [...paths];
}

function defaultBranchBase(head) {
  return git("merge-base", head, "refs/remotes/origin/main").trim();
}

const checks = {
  web: [
    "apps/web",
    [
      ["npm", "run", "lint"],
      ["npm", "test"],
      ["npm", "run", "build"],
    ],
  ],
  backend: [
    "apps/backend",
    [
      ["go", "vet", "-tags", "integration", "./..."],
      ["go", "test", "./..."],
      ["go", "build", "./..."],
    ],
  ],
  contract: [
    "docs/contracts",
    [
      ["npm", "run", "openapi:validate"],
      ["npm", "run", "openapi:lint"],
    ],
  ],
  data: [
    ".",
    [
      ["go", "vet", "./data/planning.go", "./data/planning_test.go"],
      ["go", "test", "./data/planning.go", "./data/planning_test.go"],
    ],
  ],
  holidays: [
    "scripts/holidays",
    [
      ["go", "vet", "./..."],
      ["go", "test", "./..."],
    ],
  ],
};

export function runChecks(paths, run = runCommand) {
  const selected = selectUnits(paths, { local: true });
  for (const [unit, [cwd, commands]] of Object.entries(checks)) {
    if (!selected[unit]) continue;
    for (const [command, ...args] of commands) {
      const status = run(unit, cwd, command, args);
      if (status !== 0) return status;
    }
  }
  if (
    paths.some(
      (path) => path === "lefthook.yml" || path.startsWith("scripts/ci/"),
    )
  ) {
    return run("hooks", ".", "node", ["--test", "scripts/ci/*.test.mjs"]);
  }
  return 0;
}

function runCommand(unit, cwd, command, args) {
  console.log(`[${unit}] ${command} ${args.join(" ")}`);
  // npm is a .cmd shim on Windows. Only constant commands reach this shell.
  const result =
    command === "npm" && process.platform === "win32"
      ? spawnSync("cmd.exe", ["/d", "/c", "npm.cmd", ...args], {
          cwd,
          stdio: "inherit",
        })
      : spawnSync(command, args, { cwd, stdio: "inherit" });
  if (result.error) throw result.error;
  return result.status ?? 1;
}

if (
  process.argv[1] &&
  fileURLToPath(import.meta.url) === resolve(process.argv[1])
) {
  try {
    process.exitCode = runChecks(pathsForPush(readFileSync(0, "utf8")));
  } catch (error) {
    console.error(`Pre-push checks could not run: ${error.message}`);
    process.exitCode = 1;
  }
}
