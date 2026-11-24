import { defineConfig } from "@playwright/test";

const browserNames = process.env.CI
  ? ["chromium", "firefox", "webkit"]
  : ["chromium"];

export default defineConfig({
  testDir: "./tests/e2e",
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 2 : 0,
  reporter: "list",
  use: {
    baseURL: "http://127.0.0.1:4173",
    trace: "retain-on-failure",
    viewport: { width: 1280, height: 720 },
  },
  projects: browserNames.map((browserName) => ({
    name: browserName,
    use: { browserName },
  })),
  webServer: {
    command:
      "npm --prefix web run dev -- --host 127.0.0.1 --port 4173 --strictPort",
    url: "http://127.0.0.1:4173",
    reuseExistingServer: !process.env.CI,
    timeout: 120_000,
  },
});
