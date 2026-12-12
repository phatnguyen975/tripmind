import { defineConfig, mergeConfig } from "vitest/config";
import viteConfig from "./vite.config.ts";

export default mergeConfig(
  viteConfig,
  defineConfig({
    test: {
      environment: "jsdom",
      maxWorkers: 4,
      env: {
        VITE_API_BASE_URL: "http://127.0.0.1:8080",
        VITE_AGENT_MODE: "true",
      },
      include: ["src/**/*.test.{ts,tsx}"],
      setupFiles: ["./tests/setup/vitest.ts"],
      coverage: {
        provider: "v8",
        include: ["src/**/*.{ts,tsx}"],
        exclude: ["src/**/*.test.{ts,tsx}"],
        reporter: ["text", "html"],
      },
    },
  }),
);
