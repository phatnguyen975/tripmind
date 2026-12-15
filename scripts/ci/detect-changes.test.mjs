import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import {
  changedPaths,
  comparisonForEvent,
  selectForComparison,
  selectUnits,
  units,
} from "./detect-changes.mjs";

const active = (selection) =>
  Object.keys(selection).filter((key) => selection[key]);
const base = "a".repeat(40);
const head = "b".repeat(40);
const candidate = "c".repeat(40);

test("routes changes to the owning workspace and its CI consumers", () => {
  const cases = [
    ["apps/web/src/main.tsx", ["web", "e2e"], ["web"]],
    [
      "apps/backend/internal/httpapi/router.go",
      ["backend", "contract"],
      ["backend"],
    ],
    ["docs/contracts/openapi.yaml", ["contract"], ["contract"]],
    [
      "docs/contracts/tests/api/system/health.postman_collection.json",
      ["contract"],
      ["contract"],
    ],
    ["data/planning.go", ["data"], ["data"]],
    [
      "data/vn-public-holidays/2026/holidays-VN-2026-r1.json",
      ["backend", "data"],
      ["data"],
    ],
    [
      "data/vn-public-holidays/2027/holidays-VN-2027-r1.json",
      ["backend", "data"],
      ["data"],
    ],
    [
      "data/vn-public-holidays/2028/holidays-VN-2028-r2.json",
      ["backend", "data"],
      ["data"],
    ],
    ["data/vn-public-holidays/README.md", ["data"], ["data"]],
    ["data/checked-data/hcm-r1/places.json", ["backend", "data"], ["data"]],
    [
      "data/release-inputs/hcm-r9/price-evidence.json",
      ["backend", "data"],
      ["data"],
    ],
    ["data/checked-data/README.md", ["data"], ["data"]],
    ["data/release-inputs/hcm-r9/QUALIFICATION.md", ["data"], ["data"]],
    ["scripts/holidays/testdata/official.json", ["holidays"], ["holidays"]],
  ];
  for (const [path, ci, local] of cases) {
    assert.deepEqual(active(selectUnits([path])), ci, path);
    assert.deepEqual(active(selectUnits([path], { local: true })), local, path);
  }
});

test("documentation and secret-scan changes need no application jobs", () => {
  assert.deepEqual(
    active(
      selectUnits([
        "README.md",
        "apps/web/README.md",
        "docs/blueprint/test-strategy.md",
        "docs/features/FEAT-007/evaluation-cli-contract.md",
        "docs/features/FEAT-007/feature.agenix.json",
        "docs/features/FEAT-007/spec.md",
        "tests/evaluation/README.md",
        ".github/workflows/agenix-artifacts.yml",
        ".gitleaks.toml",
      ]),
    ),
    [],
  );
});

test("individual workflows select their jobs and shared or unknown CI inputs select all", () => {
  assert.deepEqual(active(selectUnits([".github/workflows/ci-web.yml"])), [
    "web",
  ]);
  assert.deepEqual(active(selectUnits([".github/workflows/ci-tools.yml"])), [
    "data",
    "holidays",
  ]);
  for (const path of [
    "scripts/ci/detect-changes.mjs",
    ".github/workflows/ci-orchestration.yml",
    "tests/evaluation-other/input.json",
    "new-root-config.toml",
  ]) {
    assert.deepEqual(active(selectUnits([path])), units, path);
    assert.deepEqual(active(selectUnits([path], { local: true })), [], path);
  }
});

test("evaluation inputs and retained runs select the backend checks in CI", () => {
  for (const path of [
    "tests/evaluation/dev-data/places.json",
    "tests/evaluation/dev-run/report.json",
    "tests/evaluation/project-set/requests.jsonl",
    "tests/evaluation/project-set/cases.json",
    "tests/evaluation/project-set/data/weather.json",
    "tests/evaluation/travel-eval/eval.mjs",
    "tests/evaluation/travel-eval/dev-set/requests.jsonl",
  ]) {
    assert.deepEqual(active(selectUnits([path])), ["backend"], path);
    assert.deepEqual(active(selectUnits([path], { local: true })), [], path);
  }
});

test("other evaluation files do not select application jobs or suppress other changes", () => {
  const paths = [
    "tests/evaluation/README.md",
    "tests/evaluation/travel-eval/README.md",
    "tests/evaluation/project-set/README.md",
    "tests/evaluation/evidence/report.json",
  ];
  assert.deepEqual(active(selectUnits(paths)), []);
  assert.deepEqual(
    active(selectUnits([...paths, "apps/backend/cmd/eval/main.go"])),
    ["backend", "contract"],
  );
});

test("pull requests compare the base with the merge commit CI checks out", () => {
  assert.deepEqual(
    comparisonForEvent(
      "pull_request",
      { pull_request: { base: { sha: base }, head: { sha: head } } },
      candidate,
    ),
    [base, candidate],
  );
});

test("push and merge queue use their before and after commits", () => {
  assert.deepEqual(comparisonForEvent("push", { before: base, after: head }), [
    base,
    head,
  ]);
  assert.deepEqual(
    comparisonForEvent("merge_group", {
      merge_group: { base_sha: base, head_sha: head },
    }),
    [base, head],
  );
});

test("CI checks everything for missing, invalid, zero or unavailable revisions", () => {
  for (const comparison of [
    [],
    ["--all", head],
    ["0".repeat(40), head],
    [base, head],
  ]) {
    const { selected, gitleaksLogOpts } = selectForComparison(
      comparison,
      () => {
        throw new Error("missing Git object");
      },
    );
    assert.deepEqual(active(selected), units);
    assert.equal(gitleaksLogOpts, "--all HEAD");
  }
});

test("CI secret scan retains the complete commit range even for an empty tree diff", () => {
  const { selected, gitleaksLogOpts } = selectForComparison(
    [base, candidate],
    () => [],
  );
  assert.deepEqual(active(selected), []);
  assert.equal(gitleaksLogOpts, `${base}..${candidate}`);
});

test("Git diff preserves both sides of a cross-workspace rename and a deletion", (t) => {
  const directory = mkdtempSync(join(tmpdir(), "tripmind-ci-"));
  const previous = process.cwd();
  t.after(() => {
    process.chdir(previous);
    rmSync(directory, { recursive: true, force: true });
  });
  process.chdir(directory);
  const git = (...args) =>
    execFileSync("git", args, {
      encoding: "utf8",
      stdio: ["ignore", "pipe", "pipe"],
    }).trim();
  git("init", "-q");
  git("config", "user.name", "TripMind Test");
  git("config", "user.email", "tripmind@example.invalid");
  git("config", "commit.gpgsign", "false");
  git("config", "core.hooksPath", "disabled-hooks");
  mkdirSync("apps/web", { recursive: true });
  mkdirSync("apps/backend", { recursive: true });
  mkdirSync("docs/contracts", { recursive: true });
  writeFileSync("apps/web/file with spaces.txt", "fixture");
  writeFileSync("docs/contracts/obsolete.yaml", "fixture");
  git("add", ".");
  git("commit", "-qm", "Add fixture paths");
  renameSync(
    "apps/web/file with spaces.txt",
    "apps/backend/file with spaces.txt",
  );
  rmSync("docs/contracts/obsolete.yaml");
  git("add", "-A");
  git("commit", "-qm", "Move and remove fixtures");
  const paths = changedPaths(
    git("rev-parse", "HEAD^"),
    git("rev-parse", "HEAD"),
  );
  assert.deepEqual(paths, [
    "apps/backend/file with spaces.txt",
    "apps/web/file with spaces.txt",
    "docs/contracts/obsolete.yaml",
  ]);
  assert.deepEqual(active(selectUnits(paths)), [
    "web",
    "backend",
    "contract",
    "e2e",
  ]);
});
