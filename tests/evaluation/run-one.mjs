import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
const scorer = fileURLToPath(
  new URL("./travel-eval/eval.mjs", import.meta.url),
);

export function selectRequest(source, id) {
  let selected;
  for (const [index, line] of source.split(/\r?\n/).entries()) {
    if (!line.trim()) continue;
    let request;
    try {
      request = JSON.parse(line);
    } catch {
      throw new Error(`Invalid JSON on requests line ${index + 1}.`);
    }
    if (request?.id !== id) continue;
    if (selected !== undefined) {
      throw new Error(
        "The requested ID must occur exactly once in the requests file.",
      );
    }
    selected = line;
  }
  if (selected === undefined) {
    throw new Error(
      "The requested ID must occur exactly once in the requests file.",
    );
  }
  return selected + "\n";
}

function selectedRun(manifest, id) {
  const [request] = manifest.requests ?? [];
  if (manifest.requests?.length !== 1 || request?.requestId !== id) {
    throw new Error(
      "The runner manifest must describe exactly the selected request.",
    );
  }
  return request;
}

export function runOne(
  { runner, id, requests, data, calendar, runsDir, debug = false },
  execute,
) {
  const selected = selectRequest(readFileSync(requests, "utf8"), id);
  mkdirSync(runsDir, { recursive: true });
  const dir = mkdtempSync(join(runsDir, "request-"));
  const subset = join(dir, "request.jsonl");
  const out = join(dir, "out");
  writeFileSync(subset, selected, { flag: "wx" });
  const args = [
    "--data",
    data,
    "--requests",
    subset,
    "--calendar",
    calendar,
    "--out",
    out,
  ];
  if (debug) args.push("--debug");
  const runnerCode = execute(runner, args);
  if (runnerCode !== 0) return { dir, code: runnerCode };

  const manifest = JSON.parse(readFileSync(join(out, "manifest.json"), "utf8"));
  const request = selectedRun(manifest, id);
  const planPath = join(out, "plans.jsonl");
  const code = execute(process.execPath, [
    scorer,
    "--data",
    data,
    "--requests",
    subset,
    "--plans",
    planPath,
    "--tools",
    join(out, "tool-log.jsonl"),
    "--json",
    join(dir, "report.json"),
  ]);
  if (code !== 0) return { dir, code };
  const plans = readFileSync(planPath, "utf8")
    .split(/\r?\n/)
    .filter((line) => line.trim());
  const passed =
    request.outcome === "completed" &&
    request.planWritten === true &&
    plans.length === 1 &&
    JSON.parse(plans[0]).requestId === id;
  return { dir, code: passed ? 0 : 1 };
}

if (
  process.argv[1] &&
  resolve(process.argv[1]) === fileURLToPath(import.meta.url)
) {
  const [runner, id, requests, data, calendar, option, ...extra] =
    process.argv.slice(2);
  if (
    !runner ||
    !id ||
    !requests ||
    !data ||
    !calendar ||
    (option && option !== "--debug") ||
    extra.length
  ) {
    console.error(
      "Usage: node tests/evaluation/run-one.mjs <runner> <id> <requests.jsonl> <data-dir> <calendar.json> [--debug]",
    );
    process.exitCode = 2;
  } else {
    try {
      const result = runOne(
        {
          runner: resolve(runner),
          id,
          requests: resolve(requests),
          data: resolve(data),
          calendar: resolve(calendar),
          runsDir: join(root, ".agenix/evaluation/single"),
          debug: option === "--debug",
        },
        (command, args) => {
          const child = spawnSync(command, args, {
            cwd: root,
            stdio: "inherit",
          });
          if (child.error || child.status === null) {
            throw new Error("An evaluation subprocess could not complete.");
          }
          return child.status;
        },
      );
      console.error(`Single-request artifacts: ${result.dir}`);
      process.exitCode = result.code;
    } catch (error) {
      console.error(error.message);
      process.exitCode = 2;
    }
  }
}
