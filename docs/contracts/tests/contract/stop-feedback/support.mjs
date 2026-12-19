import assert from "node:assert/strict";
import { appendFile } from "node:fs/promises";
import { assertResponse, liveRequest } from "../openapi-response.mjs";

export const apiUrl = process.env.STOP_FEEDBACK_API_URL;

export const options = {
  skip: apiUrl ? false : "set STOP_FEEDBACK_API_URL to run against a backend",
};

/** A token or identifier of the seeded fixtures. */
export function fixture(name) {
  const value = process.env[`STOP_FEEDBACK_${name}`];
  assert.ok(value, `STOP_FEEDBACK_${name} is not set`);
  return value;
}

export const paths = {
  scheduleReports: "/schedules/{scheduleId}/stop-reports",
  myReports: "/stop-reports",
  adminReports: "/admin/stop-reports",
  adminReport: "/admin/stop-reports/{reportId}",
};

/**
 * Sends a request as the named account, or signed out when it is null, and
 * checks the documented response of the operation. The body is also recorded,
 * so the Go test that runs these files can validate it against its schema.
 */
export async function call(
  path,
  { method = "GET", params = {}, query = "", as, body, contentType, status },
) {
  const target =
    path.replace(/\{(\w+)\}/g, (_, name) => params[name]) +
    (query ? `?${query}` : "");
  const headers = {};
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
  return JSON.parse(text);
}

/** A problem response with the given type suffix. */
export function assertProblem(problem, type) {
  assert.equal(problem.type, `urn:tripmind:problem:${type}`);
}
