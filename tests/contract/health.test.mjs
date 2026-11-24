import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { dirname, resolve } from "node:path";
import test from "node:test";
import { parse } from "yaml";

const specPath = process.env.OPENAPI_FILE
  ? resolve(process.env.OPENAPI_FILE)
  : resolve("docs/contracts/openapi.yaml");
const contract = parse(await readFile(specPath, "utf8"));
const pathItemRef = contract.paths?.["/health"]?.$ref;
assert.ok(pathItemRef, "OpenAPI must reference the GET /health path item");

const pathItemPath = resolve(dirname(specPath), pathItemRef);
const pathItem = parse(await readFile(pathItemPath, "utf8"));
const operation = pathItem.get;
const baseUrl = process.env.API_BASE_URL ?? contract.servers?.[0]?.url;

assert.ok(operation, "OpenAPI must define GET /health");
assert.ok(baseUrl, "Set API_BASE_URL or define an OpenAPI server URL");

test("GET /health returns a response allowed by its OpenAPI contract", async () => {
  const response = await fetch(new URL("/health", baseUrl), {
    signal: AbortSignal.timeout(5_000),
  });
  const status = String(response.status);
  const responseContract =
    operation.responses[status] ??
    Object.entries(operation.responses).find(
      ([range]) => /^[1-5]XX$/.test(range) && range[0] === status[0],
    )?.[1] ??
    operation.responses.default;

  assert.ok(
    responseContract,
    `GET /health returned undocumented status ${status}`,
  );

  const body = await response.arrayBuffer();
  const content = responseContract.content;
  if (!content || Object.keys(content).length === 0) {
    assert.equal(body.byteLength, 0, "OpenAPI declares no response body");
  } else {
    const contentType = response.headers
      .get("content-type")
      ?.split(";", 1)[0]
      .trim();
    assert.ok(
      contentType && content[contentType],
      `Undocumented response media type: ${contentType}`,
    );
  }
});
