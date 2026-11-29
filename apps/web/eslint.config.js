import js from "@eslint/js";
import { defineConfig, globalIgnores } from "eslint/config";
import reactHooks from "eslint-plugin-react-hooks";
import reactRefresh from "eslint-plugin-react-refresh";
import globals from "globals";
import tseslint from "typescript-eslint";
import importBoundaries from "./eslint/import-boundaries.js";

export default defineConfig([
  globalIgnores([
    "dist",
    "coverage",
    "test-results",
    "playwright-report",
    "blob-report",
    ".playwright-cli",
    "playwright/.auth",
  ]),
  {
    files: ["**/*.{js,ts,tsx}"],
    extends: [js.configs.recommended, tseslint.configs.recommended],
  },
  {
    files: ["src/**/*.{js,ts,tsx}", "tests/e2e/**/*.{ts,tsx}"],
    languageOptions: { globals: globals.browser },
  },
  {
    files: ["src/**/*.{js,ts,tsx}"],
    extends: [reactHooks.configs.flat.recommended, reactRefresh.configs.vite],
    plugins: { tripmind: { rules: { "import-boundaries": importBoundaries } } },
    rules: { "tripmind/import-boundaries": "error" },
  },
  {
    files: ["*.config.{js,ts}", "eslint/**/*.js", "tests/**/*.{ts,tsx}"],
    languageOptions: { globals: globals.node },
  },
]);
