import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// Cloudflare Pages sets CF_PAGES_COMMIT_SHA to the commit it builds. Use it as
// the web revision unless the build sets VITE_APP_REVISION itself.
const { VITE_APP_REVISION, CF_PAGES_COMMIT_SHA } = process.env;
const hostRevision = VITE_APP_REVISION ? undefined : CF_PAGES_COMMIT_SHA;

export default defineConfig({
  define: hostRevision
    ? { "import.meta.env.VITE_APP_REVISION": JSON.stringify(hostRevision) }
    : {},
  plugins: [react(), tailwindcss()],
  resolve: { tsconfigPaths: true },
});
