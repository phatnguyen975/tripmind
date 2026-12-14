// Runs agent-planning.postman_collection.json against a journey harness of its
// own: disposable PostgreSQL 18, the Go API with Agent Mode on and the scripted
// model. It needs Docker and Go. Extra arguments go to the Postman CLI.
import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import readline from "node:readline";
import { fileURLToPath } from "node:url";

const scenarioDir = path.dirname(fileURLToPath(import.meta.url));
const contractsDir = path.resolve(scenarioDir, "../../..");
const backendDir = path.resolve(contractsDir, "../../apps/backend");
const webOrigin = "http://127.0.0.1:4173";
// Kept after the run as its evidence; the next run replaces it.
const logFile = path.join(contractsDir, "journey-logs/agent-planning.log");
const buildDir = fs.mkdtempSync(path.join(os.tmpdir(), "tripmind-agent-api-"));
const harnessBin = path.join(
  buildDir,
  process.platform === "win32" ? "journeyharness.exe" : "journeyharness",
);

const build = spawnSync(
  "go",
  ["build", "-o", harnessBin, "./cmd/journeyharness"],
  { cwd: backendDir, stdio: "inherit" },
);
if (build.status !== 0) {
  fs.rmSync(buildDir, { recursive: true, force: true });
  process.exit(build.status ?? 1);
}

// The harness stops when its standard input closes, which also covers this
// process ending early.
const harness = spawn(
  harnessBin,
  ["--web-origin", webOrigin, "--log-file", logFile],
  { cwd: backendDir, stdio: ["pipe", "pipe", "inherit"] },
);
const stopped = new Promise((resolve) => harness.once("exit", resolve));

async function stop() {
  harness.stdin.end();
  const kill = setTimeout(() => harness.kill("SIGKILL"), 20_000);
  await stopped;
  clearTimeout(kill);
  fs.rmSync(buildDir, { recursive: true, force: true });
}

const ready = await new Promise((resolve, reject) => {
  const lines = readline.createInterface({ input: harness.stdout });
  const timer = setTimeout(
    () => reject(new Error("timed out waiting for the journey harness")),
    120_000,
  );
  lines.on("line", (line) => {
    if (!line.startsWith("{")) return;
    clearTimeout(timer);
    resolve(JSON.parse(line));
  });
  harness.once("exit", (code) => {
    clearTimeout(timer);
    reject(new Error(`the journey harness exited early (${code})`));
  });
}).catch(async (error) => {
  await stop();
  throw error;
});

const postman = spawn(
  process.platform === "win32" ? "npm.cmd" : "npm",
  [
    "exec",
    "--no",
    "--",
    "postman",
    "collection",
    "run",
    path.join(scenarioDir, "agent-planning.postman_collection.json"),
    "--env-var",
    `baseUrl=${ready.apiUrl}`,
    "--env-var",
    `controlUrl=${ready.controlUrl}`,
    "--env-var",
    `webOrigin=${webOrigin}`,
    ...process.argv.slice(2),
  ],
  {
    cwd: contractsDir,
    stdio: "inherit",
    shell: process.platform === "win32",
  },
);
const exitCode = await new Promise((resolve) =>
  postman.once("exit", (code) => resolve(code ?? 1)),
);

await stop();
process.exit(exitCode);
