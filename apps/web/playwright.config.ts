import { defineConfig, devices } from "@playwright/test";

const baseURL = "http://127.0.0.1:4173";

export default defineConfig({
  testDir: "./tests/e2e",
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: { baseURL, trace: "retain-on-failure", screenshot: "only-on-failure" },
  projects: [
    {
      name: "chromium",
      testIgnore: ["**/journeys/**"],
      use: { ...devices["Desktop Chrome"] },
    },
    {
      name: "journeys",
      testDir: "./tests/e2e/journeys",
      fullyParallel: false,
      workers: 1,
      use: { ...devices["Desktop Chrome"] },
    },
  ],
  webServer: {
    command: "npm run dev -- --host 127.0.0.1 --port 4173 --strictPort",
    url: baseURL,
    timeout: 60_000,
    env: {
      VITE_API_BASE_URL:
        process.env.VITE_API_BASE_URL || "http://127.0.0.1:8080",
      VITE_GOOGLE_CLIENT_ID:
        process.env.VITE_GOOGLE_CLIENT_ID || "e2e-google-client-id",
      VITE_AGENT_MODE: "true",
      // A fixed revision, so browser checks know what the footer shows.
      VITE_APP_REVISION: "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903",
    },
  },
});
