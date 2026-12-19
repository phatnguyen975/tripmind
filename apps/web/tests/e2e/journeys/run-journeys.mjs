import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import readline from "node:readline";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const webDir = path.resolve(__dirname, "../../..");
const backendDir = path.resolve(webDir, "../backend");
// Outside test-results/, which Playwright empties when a run starts.
const logFile = path.resolve(webDir, "journey-logs/backend.log");
const buildDir = fs.mkdtempSync(path.join(os.tmpdir(), "tripmind-journey-"));
const harnessBin = path.join(
  buildDir,
  process.platform === "win32" ? "journeyharness.exe" : "journeyharness",
);

const buildResult = spawnSync(
  "go",
  ["build", "-o", harnessBin, "./cmd/journeyharness"],
  { cwd: backendDir, stdio: "inherit" },
);
if (buildResult.status !== 0) {
  fs.rmSync(buildDir, { recursive: true, force: true });
  process.exit(buildResult.status ?? 1);
}

const extraArgs = process.argv.slice(2);

// Real-model mode is opt-in: the path of a git-ignored settings file that
// holds the endpoint, model and key. The key stays in that file and the
// harness; it never reaches an argument, the environment or a log.
const realModelSettings = process.env.JOURNEY_REAL_MODEL_SETTINGS?.trim();
// Alternatively, JOURNEY_REAL_MODEL_ENV names a git-ignored env file, such as
// apps/backend/.env, whose AGENT_MODEL_* variables hold the same values.
const realModelEnv = process.env.JOURNEY_REAL_MODEL_ENV?.trim();
if (realModelSettings && realModelEnv) {
  console.error(
    "Set either JOURNEY_REAL_MODEL_SETTINGS or JOURNEY_REAL_MODEL_ENV, not both.",
  );
  process.exit(1);
}
const harnessArgs = [
  "--web-origin",
  "http://127.0.0.1:4173",
  "--log-file",
  logFile,
];
if (realModelSettings) {
  harnessArgs.push("--real-model-settings", path.resolve(realModelSettings));
}
if (realModelEnv) {
  harnessArgs.push("--real-model-env", path.resolve(realModelEnv));
}

const harness = spawn(harnessBin, harnessArgs, {
  cwd: backendDir,
  stdio: ["pipe", "pipe", "pipe"],
});

let stderrBuf = "";
harness.stderr.on("data", (chunk) => {
  stderrBuf += chunk.toString();
});

let shuttingDown = false;

const ready = await new Promise((resolve, reject) => {
  const rl = readline.createInterface({ input: harness.stdout });
  const timer = setTimeout(() => {
    rl.close();
    reject(new Error(`Timed out waiting for journeyharness.\n${stderrBuf}`));
  }, 120_000);

  rl.on("line", (line) => {
    if (!line.startsWith("{")) return;
    clearTimeout(timer);
    rl.close();
    try {
      resolve(JSON.parse(line));
    } catch (err) {
      reject(
        new Error(`Invalid ready JSON from journeyharness: ${line}\n${err}`),
      );
    }
  });

  harness.once("exit", (code) => {
    clearTimeout(timer);
    rl.close();
    reject(new Error(`journeyharness exited early (${code}).\n${stderrBuf}`));
  });
}).catch(async (err) => {
  await shutdownHarness();
  throw err;
});

async function shutdownHarness() {
  if (shuttingDown) return;
  shuttingDown = true;
  if (harness.exitCode === null) {
    harness.kill("SIGTERM");
    await new Promise((resolve) => {
      const killTimer = setTimeout(() => {
        if (harness.exitCode === null) harness.kill("SIGKILL");
        resolve();
      }, 20_000);
      harness.once("exit", () => {
        clearTimeout(killTimer);
        resolve();
      });
    });
  }
  fs.rmSync(buildDir, { recursive: true, force: true });
}

for (const sig of ["SIGINT", "SIGTERM"]) {
  process.on(sig, async () => {
    await shutdownHarness();
    process.exit(1);
  });
}

const pw = spawn(
  process.platform === "win32" ? "npx.cmd" : "npx",
  ["playwright", "test", "--project=journeys", ...extraArgs],
  {
    cwd: webDir,
    stdio: "inherit",
    shell: process.platform === "win32",
    env: {
      ...process.env,
      VITE_API_BASE_URL: ready.apiUrl,
      VITE_GOOGLE_CLIENT_ID: ready.googleClientId,
      JOURNEY_API_URL: ready.apiUrl,
      JOURNEY_CONTROL_URL: ready.controlUrl,
      JOURNEY_GOOGLE_CLIENT_ID: ready.googleClientId,
      JOURNEY_LOG_FILE: ready.logFile,
      JOURNEY_MODEL: ready.model === "real" ? "real" : "scripted",
      JOURNEY_RELEASE: ready.release ? JSON.stringify(ready.release) : "",
    },
  },
);

const exitCode = await new Promise((resolve) => {
  pw.once("exit", (code) => resolve(code ?? 1));
});

await shutdownHarness();
process.exit(exitCode);
