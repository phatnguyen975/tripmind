import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { parse } from "yaml";

const entryURL = new URL("../../../openapi.yaml", import.meta.url);

test("GET /health conforms to OpenAPI", async () => {
  const document = parse(await readFile(entryURL, "utf8"));
  const ref = document.paths?.["/health"]?.$ref;
  assert.ok(ref, "OpenAPI must reference the /health path item");

  const path = parse(await readFile(new URL(ref, entryURL), "utf8"));
  const operation = path.get;
  assert.ok(operation, "OpenAPI must define GET /health");

  const baseURL = process.env.API_BASE_URL ?? document.servers?.[0]?.url;
  assert.ok(baseURL, "Set API_BASE_URL or document a local server URL");
  const response = await fetch(new URL("/health", baseURL), {
    redirect: "manual",
    signal: AbortSignal.timeout(5_000),
  });

  const documentedResponse = operation.responses?.[String(response.status)];
  assert.ok(
    documentedResponse,
    `Undocumented health status ${response.status}`,
  );
  assert.equal(documentedResponse.content, undefined, "Health defines no body");
  assert.equal((await response.arrayBuffer()).byteLength, 0);
});
