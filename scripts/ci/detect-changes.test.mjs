import assert from "node:assert/strict";
import test from "node:test";
import {
  comparisonForEvent,
  parseNameStatusZ,
  selectUnits,
} from "./detect-changes.mjs";

test("selects web and E2E only for web changes", () => {
  assert.deepEqual(selectUnits(["web/src/main.tsx"]), {
    web: true,
    backend: false,
    contract: false,
    e2e: true,
  });
});

test("selects backend and contract for backend changes", () => {
  assert.deepEqual(selectUnits(["backend/internal/httpapi/router.go"]), {
    web: false,
    backend: true,
    contract: true,
    e2e: false,
  });
});

test("selects only contract for contract artifacts", () => {
  assert.deepEqual(selectUnits(["docs/contracts/openapi.yaml"]), {
    web: false,
    backend: false,
    contract: true,
    e2e: false,
  });
});

test("shared workflow changes select every flow", () => {
  assert.deepEqual(selectUnits([".github/workflows/ci-web.yml"]), {
    web: true,
    backend: true,
    contract: true,
    e2e: true,
  });
});

test("root tooling manifests select only the flows using root tooling", () => {
  assert.deepEqual(selectUnits(["package-lock.json"]), {
    web: false,
    backend: false,
    contract: true,
    e2e: true,
  });
});

test("unknown paths fail open to all flows", () => {
  assert.deepEqual(selectUnits(["new-root-config.toml"]), {
    web: true,
    backend: true,
    contract: true,
    e2e: true,
  });
});

test("renames include both old and new paths; deletions retain their path", () => {
  const paths = parseNameStatusZ(
    "R100\0web/src/old.tsx\0backend/new.go\0D\0docs/contracts/obsolete.yaml\0",
  );
  assert.deepEqual(paths, [
    "web/src/old.tsx",
    "backend/new.go",
    "docs/contracts/obsolete.yaml",
  ]);
  assert.deepEqual(selectUnits(paths), {
    web: true,
    backend: true,
    contract: true,
    e2e: true,
  });
});

test("pushes without a comparable before revision select all flows", () => {
  assert.equal(
    comparisonForEvent("push", {
      before: "0".repeat(40),
      after: "a".repeat(40),
    }),
    null,
  );
});

test("pull request comparison uses merge base and head", () => {
  assert.deepEqual(
    comparisonForEvent("pull_request", {
      pull_request: { base: { sha: "base" }, head: { sha: "head" } },
    }),
    { base: "base", head: "head", mergeBase: true },
  );
});

test("merge queue comparison uses base and head", () => {
  assert.deepEqual(
    comparisonForEvent("merge_group", {
      merge_group: { base_sha: "base", head_sha: "head" },
    }),
    { base: "base", head: "head" },
  );
});

test("API collections remain outside CI until API checks are adopted", () => {
  assert.deepEqual(selectUnits(["tests/api/health.postman_collection.json"]), {
    web: false,
    backend: false,
    contract: false,
    e2e: false,
  });
});
