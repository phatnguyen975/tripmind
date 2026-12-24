// @vitest-environment node
import { mkdtemp, readdir, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, relative } from "node:path";
import { fileURLToPath } from "node:url";
import { build, resolveConfig } from "vite";
import {
  afterAll,
  afterEach,
  beforeAll,
  describe,
  expect,
  it,
  vi,
} from "vitest";

const webRoot = fileURLToPath(new URL("../../..", import.meta.url));
const revision = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903";

/** Backend credential settings, which the web build must never pick up. */
const canaries = [
  "AGENT_MODEL_API_KEY",
  "MATCHING_MODEL_API_KEY",
  "DATABASE_URL",
  "GOOGLE_CLIENT_SECRET",
  "GMAIL_REFRESH_TOKEN",
  "ACCESS_TOKEN_SIGNING_KEY",
  "ACTIVATION_CODE_DIGEST_KEY",
  "REGISTRATION_REF_SIGNING_KEY",
  "OTEL_EXPORTER_OTLP_HEADERS",
  "R2_SECRET_ACCESS_KEY",
].map((name) => ({ name, value: `canary-${name.toLowerCase()}-5b1e9d` }));

describe("Production bundle (FEAT-013-T03.5)", () => {
  let workspace = "";
  let files: { path: string; content: Buffer }[] = [];

  beforeAll(async () => {
    workspace = await mkdtemp(join(tmpdir(), "tripmind-bundle-"));
    const outDir = join(workspace, "dist");
    // Without this, Vite builds for development under Vitest.
    vi.stubEnv("NODE_ENV", "production");
    vi.stubEnv("VITE_AGENT_MODE", undefined);
    vi.stubEnv("VITE_APP_REVISION", revision);
    for (const { name, value } of canaries) vi.stubEnv(name, value);

    await build({
      root: webRoot,
      mode: "production",
      // A developer's local .env files must not shape the result.
      envDir: workspace,
      logLevel: "error",
      build: { outDir },
    });

    const entries = await readdir(outDir, {
      recursive: true,
      withFileTypes: true,
    });
    files = await Promise.all(
      entries
        .filter((entry) => entry.isFile())
        .map(async (entry) => {
          const path = join(entry.parentPath, entry.name);
          return {
            path: relative(outDir, path),
            content: await readFile(path),
          };
        }),
    );
  }, 60_000);

  afterAll(async () => {
    vi.unstubAllEnvs();
    if (workspace) await rm(workspace, { recursive: true, force: true });
  });

  const filesContaining = (value: string) =>
    files
      .filter((file) => file.content.includes(value))
      .map(({ path }) => path);

  it("carries the configured web revision", () => {
    expect(filesContaining(revision)).toContainEqual(
      expect.stringMatching(/\.js$/),
    );
  });

  it("carries no backend credential setting", () => {
    expect(files.length).toBeGreaterThan(0);
    const leaks = canaries.flatMap(({ name, value }) =>
      filesContaining(value).map((path) => `${name} in ${path}`),
    );

    expect(leaks).toEqual([]);
  });
});

describe("Web revision from the host", () => {
  const hostRevision = "3ea1d2e0000000000000000000000000000000aa";

  afterEach(() => vi.unstubAllEnvs());

  const definedRevision = async (own?: string, host?: string) => {
    vi.stubEnv("VITE_APP_REVISION", own);
    vi.stubEnv("CF_PAGES_COMMIT_SHA", host);
    const config = await resolveConfig(
      { root: webRoot, envDir: tmpdir(), logLevel: "error" },
      "build",
      "production",
      "production",
    );
    return config.define?.["import.meta.env.VITE_APP_REVISION"];
  };

  it("uses the Cloudflare Pages commit when no revision is set", async () => {
    expect(await definedRevision(undefined, hostRevision)).toBe(
      JSON.stringify(hostRevision),
    );
  });

  it("keeps a revision that the build sets", async () => {
    expect(await definedRevision(revision, hostRevision)).toBeUndefined();
  });

  it("sets nothing outside Cloudflare Pages", async () => {
    expect(await definedRevision()).toBeUndefined();
  });
});
