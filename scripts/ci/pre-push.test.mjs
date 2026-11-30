import assert from "node:assert/strict";
import test from "node:test";
import { selectUnits } from "./detect-changes.mjs";
import { pathsForPush, runChecks } from "./pre-push.mjs";

const base = "a".repeat(40);
const head = "b".repeat(40);
const candidate = "c".repeat(40);
const active = (selection) =>
  Object.keys(selection).filter((key) => selection[key]);

test("pre-push runs only the commands for the changed workspace", () => {
  const cases = [
    [
      "apps/web/src/App.tsx",
      "web",
      "apps/web",
      ["npm run lint", "npm test", "npm run build"],
    ],
    [
      "apps/backend/go.mod",
      "backend",
      "apps/backend",
      ["go vet -tags integration ./...", "go test ./...", "go build ./..."],
    ],
    [
      "docs/contracts/openapi.yaml",
      "contract",
      "docs/contracts",
      ["npm run openapi:validate", "npm run openapi:lint"],
    ],
    [
      "data/planning.go",
      "data",
      ".",
      [
        "go vet ./data/planning.go ./data/planning_test.go",
        "go test ./data/planning.go ./data/planning_test.go",
      ],
    ],
    [
      "scripts/holidays/main.go",
      "holidays",
      "scripts/holidays",
      ["go vet ./...", "go test ./..."],
    ],
    ["lefthook.yml", "hooks", ".", ["node --test scripts/ci/*.test.mjs"]],
    [
      "scripts/ci/pre-push.mjs",
      "hooks",
      ".",
      ["node --test scripts/ci/*.test.mjs"],
    ],
  ];
  for (const [path, expectedUnit, expectedCwd, expectedCommands] of cases) {
    const commands = [];
    assert.equal(
      runChecks([path], (unit, cwd, command, args) => {
        assert.equal(unit, expectedUnit);
        assert.equal(cwd, expectedCwd);
        commands.push([command, ...args].join(" "));
        return 0;
      }),
      0,
    );
    assert.deepEqual(commands, expectedCommands, path);
  }
});

test("pre-push skips unrelated paths and stops when a selected command fails", () => {
  assert.equal(
    runChecks(["README.md"], () => assert.fail("unexpected command")),
    0,
  );
  const commands = [];
  assert.equal(
    runChecks(
      ["apps/web/src/App.tsx", "apps/backend/go.mod"],
      (unit, cwd, command, args) => {
        commands.push([command, ...args].join(" "));
        return commands.length === 2 ? 7 : 0;
      },
    ),
    7,
  );
  assert.deepEqual(commands, ["npm run lint", "npm test"]);
});

test("pre-push uses each advertised update and skips tag and branch deletion", () => {
  const zero = "0".repeat(40);
  const updates = [
    `refs/heads/web ${head} refs/heads/web ${base}`,
    `refs/heads/new ${candidate} refs/heads/new ${zero}`,
    `refs/tags/release ${head} refs/tags/release ${zero}`,
    `(delete) ${zero} refs/heads/obsolete ${base}`,
  ].join("\n");
  const ranges = [];
  const paths = pathsForPush(
    updates,
    (from, to) => {
      ranges.push([from, to]);
      return to === candidate
        ? ["data/planning.go"]
        : ["apps/web/src/main.tsx"];
    },
    (commit) => {
      assert.equal(commit, candidate);
      return head;
    },
  );
  assert.deepEqual(ranges, [
    [base, head],
    [head, candidate],
  ]);
  assert.deepEqual(active(selectUnits(paths, { local: true })), [
    "web",
    "data",
  ]);
  assert.deepEqual(pathsForPush(""), []);
});

test("pre-push reports missing comparison history instead of selecting unrelated units", () => {
  const update = `refs/heads/web ${head} refs/heads/web ${base}`;
  assert.throws(
    () =>
      pathsForPush(update, () => {
        throw new Error("missing Git object");
      }),
    /missing Git object/,
  );
});
