import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// Cloudflare Pages sets CF_PAGES_COMMIT_SHA to the commit it builds. Such a
// build reports that commit and its own time, unless it sets them itself.
// Pages builds every push to main, so the web can be newer than the backend.
const { VITE_APP_REVISION, VITE_APP_BUILT_AT, CF_PAGES_COMMIT_SHA } =
  process.env;
const define: Record<string, string> = {};
if (CF_PAGES_COMMIT_SHA && !VITE_APP_REVISION) {
  define["import.meta.env.VITE_APP_REVISION"] =
    JSON.stringify(CF_PAGES_COMMIT_SHA);
}
if (CF_PAGES_COMMIT_SHA && !VITE_APP_BUILT_AT) {
  const builtAt = new Date().toISOString().replace(/\.\d{3}Z$/, "Z");
  define["import.meta.env.VITE_APP_BUILT_AT"] = JSON.stringify(builtAt);
}

export default defineConfig({
  define,
  plugins: [react(), tailwindcss()],
  resolve: { tsconfigPaths: true },
});
