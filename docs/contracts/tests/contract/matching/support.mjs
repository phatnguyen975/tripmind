import assert from "node:assert/strict";
import { appendFile } from "node:fs/promises";
import { assertResponse, liveRequest } from "../openapi-response.mjs";

export const apiUrl = process.env.MATCHING_API_URL;

export const options = {
  skip: apiUrl ? false : "set MATCHING_API_URL to run against a backend",
};

export function fixture(name) {
  const value = process.env[`MATCHING_${name}`];
  assert.ok(value, `MATCHING_${name} is not set`);
  return value;
}

export const paths = {
  consent: "/matching/consent",
  candidates: "/matching/candidates",
  blocks: "/matching/blocks",
  block: "/matching/blocks/{memberId}",
  reports: "/matching/reports",
  adminReports: "/admin/member-reports",
};

export async function call(
  path,
  {
    method = "GET",
    params = {},
    query = "",
    as,
    body,
    headers: extraHeaders = {},
    contentType,
    status,
  },
) {
  const target =
    path.replace(/\{(\w+)\}/g, (_, name) => params[name]) +
    (query ? `?${query}` : "");
  const headers = { ...extraHeaders };
  if (as) headers.Authorization = `Bearer ${fixture(`${as}_TOKEN`)}`;
  if (body !== undefined) {
    headers["Content-Type"] = contentType ?? "application/json";
  }
  const response = await liveRequest(
    target,
    {
      method,
      headers,
      body:
        body === undefined || typeof body === "string"
          ? body
          : JSON.stringify(body),
    },
    apiUrl,
  );
  const text = await response.clone().text();
  await assertResponse(path, method, response, status);
  assert.equal(response.headers.get("cache-control"), "no-store");
  await appendFile(
    fixture("RESPONSES_FILE"),
    `${JSON.stringify({ path, method: method.toLowerCase(), status, body: text })}\n`,
  );
  return text ? JSON.parse(text) : null;
}

export function assertProblem(problem, type) {
  assert.equal(problem.type, `urn:tripmind:problem:${type}`);
}
