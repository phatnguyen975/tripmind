import assert from "node:assert/strict";
import test from "node:test";
import { assertResponse, liveRequest } from "../openapi-response.mjs";

const API_VERSION_RE = /^[0-9]+\.[0-9]+\.[0-9]+$/;
const REVISION_RE = /^([0-9a-f]{40}|dev)$/;
const SHORT_REVISION_RE = /^([0-9a-f]{8}|dev)$/;
const RFC3339_UTC_RE = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/;

test("GET /version conforms to OpenAPI", async () => {
  const response = await liveRequest("/version");
  await assertResponse("/version", "GET", response.clone(), 200);

  assert.equal(response.headers.get("cache-control"), "no-store");

  const body = await response.json();
  assert.deepEqual(Object.keys(body).sort(), [
    "apiVersion",
    "builtAt",
    "revision",
    "shortRevision",
  ]);
  assert.match(body.apiVersion, API_VERSION_RE);
  assert.match(body.revision, REVISION_RE);
  assert.match(body.shortRevision, SHORT_REVISION_RE);

  if (body.revision === "dev") {
    assert.equal(body.shortRevision, "dev");
  } else {
    assert.equal(body.shortRevision, body.revision.slice(0, 8));
  }

  if (body.builtAt !== null) {
    assert.equal(typeof body.builtAt, "string");
    assert.match(body.builtAt, RFC3339_UTC_RE);
    assert.ok(!Number.isNaN(Date.parse(body.builtAt)));
  }
});
