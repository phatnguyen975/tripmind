import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { parse } from "yaml";

const entryURL = new URL("../../openapi.yaml", import.meta.url);
const read = async (url) => parse(await readFile(url, "utf8"));
const document = await read(entryURL);

export function liveRequest(path, options, baseOverride) {
  const base =
    baseOverride ?? process.env.API_BASE_URL ?? document.servers?.[0]?.url;
  assert.ok(base, "Set API_BASE_URL or document a local server URL");
  return fetch(new URL(path, base), {
    redirect: "manual",
    signal: AbortSignal.timeout(5_000),
    ...options,
  });
}

export async function assertResponse(path, method, response, expectedStatus) {
  const ref = document.paths?.[path]?.$ref;
  assert.ok(ref, `OpenAPI must reference ${path}`);
  const pathURL = new URL(ref, entryURL);
  const operation = (await read(pathURL))[method.toLowerCase()];
  assert.ok(operation, `OpenAPI must document ${method} ${path}`);
  assert.equal(response.status, expectedStatus);
  let expected = operation.responses?.[String(expectedStatus)];
  assert.ok(expected, `Undocumented status ${expectedStatus}`);
  if (expected.$ref) {
    expected = await read(new URL(expected.$ref, pathURL));
  }
  for (const header of Object.keys(expected.headers ?? {})) {
    assert.ok(
      response.headers.has(header),
      `Missing documented header ${header}`,
    );
  }
  if (!expected.content) {
    assert.equal((await response.arrayBuffer()).byteLength, 0);
    return;
  }
  const mediaType = response.headers.get("content-type")?.split(";")[0];
  assert.ok(
    Object.hasOwn(expected.content, mediaType),
    "Unexpected response media type",
  );
}
