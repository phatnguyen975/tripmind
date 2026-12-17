import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { join, resolve } from "node:path";
import test from "node:test";
import { runOne, selectRequest } from "./run-one.mjs";

const data = resolve("tests/evaluation/travel-eval/fixtures");
const example = join(data, "example");
const request = readFileSync(join(example, "request.jsonl"), "utf8");
const plan = readFileSync(join(example, "plan.jsonl"), "utf8");
const tools = readFileSync(join(example, "tool-log.jsonl"), "utf8");
const id = JSON.parse(request).id;

test("selects the exact source line and rejects missing or repeated IDs", () => {
  assert.equal(
    selectRequest('{"id":"other"}\r\n' + request, id).trimEnd(),
    request.trimEnd(),
  );
  assert.throws(() => selectRequest(request, "missing"), /exactly once/);
  assert.throws(
    () => selectRequest(request.trim() + "\n" + request, id),
    /exactly once/,
  );
});

test("invalid source JSON reports its line without echoing the input", () => {
  assert.throws(
    () => selectRequest(request.trim() + "\n{private-value\n", id),
    {
      message: "Invalid JSON on requests line 2.",
    },
  );
});

for (const scenario of [
  { name: "passing fixture", code: 0 },
  { name: "runner failure", runnerCode: 2, code: 2 },
  { name: "missing plan", plans: "", outcome: "failed", code: 1 },
  {
    name: "scorer rejects a slow plan",
    plans: JSON.stringify({ ...JSON.parse(plan), seconds: 60 }),
    code: 1,
  },
  { name: "unexpected manifest request", extraRequest: true, code: 2 },
  { name: "unexpected extra plan", plans: plan.trim() + "\n" + plan, code: 1 },
  {
    name: "limited runner result despite a passing plan",
    outcome: "limited",
    code: 1,
  },
]) {
  test(scenario.name, (t) => {
    const base = resolve(".agenix/phase-2");
    mkdirSync(base, { recursive: true });
    const dir = mkdtempSync(join(base, "run-one-test-"));
    t.after(() => rmSync(dir, { recursive: true }));
    let scored = false;
    const invoke = () =>
      runOne(
        {
          runner: "fake-runner",
          id,
          requests: join(example, "request.jsonl"),
          data,
          calendar: "unused-calendar",
          runsDir: dir,
        },
        (command, args) => {
          if (command !== "fake-runner") {
            scored = true;
            const result = spawnSync(command, args, { encoding: "utf8" });
            assert.equal(result.error, undefined);
            return result.status;
          }
          assert.equal(
            readFileSync(args[args.indexOf("--requests") + 1], "utf8"),
            request.trimEnd() + "\n",
          );
          if (scenario.runnerCode) return scenario.runnerCode;
          const out = args[args.indexOf("--out") + 1];
          mkdirSync(out);
          const records = [
            {
              requestId: id,
              outcome: scenario.outcome ?? "completed",
              planWritten: scenario.plans !== "",
            },
          ];
          if (scenario.extraRequest) records.push({ requestId: "unexpected" });
          writeFileSync(
            join(out, "manifest.json"),
            JSON.stringify({ requests: records }),
          );
          writeFileSync(join(out, "plans.jsonl"), scenario.plans ?? plan);
          writeFileSync(join(out, "tool-log.jsonl"), tools);
          writeFileSync(join(out, "run-evidence.jsonl"), "");
          return 0;
        },
      );
    if (scenario.extraRequest) {
      assert.throws(invoke, /exactly the selected request/);
    } else {
      const result = invoke();
      assert.equal(result.code, scenario.code);
      if (!scenario.runnerCode) {
        assert.equal(
          typeof JSON.parse(
            readFileSync(join(result.dir, "report.json"), "utf8"),
          ),
          "object",
        );
      }
    }
    assert.equal(scored, !scenario.runnerCode && !scenario.extraRequest);
  });
}
