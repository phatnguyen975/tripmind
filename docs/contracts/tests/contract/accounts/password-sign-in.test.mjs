import assert from "node:assert/strict";
import test from "node:test";
import { assertResponse, liveRequest } from "../openapi-response.mjs";

const path = "/accounts/session";
const origin = "http://127.0.0.1:5173";
const email = "contract-member@example.test";

const signIn = (password) =>
  liveRequest(
    path,
    {
      method: "POST",
      headers: { Origin: origin, "Content-Type": "application/json" },
      body: JSON.stringify({ email, password }),
    },
    process.env.PASSWORD_SESSION_API_URL,
  );

test("password sign-in rejects invalid credentials using the documented response", async () => {
  const response = await signIn("wrong-fixture");
  await assertResponse(path, "POST", response, 401);
  assert.equal(
    response.headers.get("content-type")?.split(";")[0],
    "application/problem+json",
  );
  assert.equal(response.headers.get("cache-control"), "no-store");
  assert.equal(response.headers.get("set-cookie"), null);

  const problem = await response.json();
  assert.equal(problem.type, "urn:tripmind:problem:sign-in-rejected");
  assert.equal(problem.status, 401);
  assert.equal(typeof problem.title, "string");
  assert.equal(typeof problem.detail, "string");
  assert.equal(problem.errors, undefined);
});

test("password sign-in returns the documented session response", async () => {
  const response = await signIn("contract-fixture");
  await assertResponse(path, "POST", response, 200);
  assert.equal(
    response.headers.get("content-type")?.split(";")[0],
    "application/json",
  );
  assert.equal(response.headers.get("cache-control"), "no-store");
  assert.equal(response.headers.get("access-control-allow-origin"), origin);

  const cookie = response.headers.get("set-cookie") ?? "";
  assert.ok(cookie.startsWith("tripmind_refresh="));
  for (const attribute of [
    "Path=/accounts/session",
    "HttpOnly",
    "Secure",
    "SameSite=Strict",
  ]) {
    assert.ok(
      cookie.includes(attribute),
      `refresh cookie includes ${attribute}`,
    );
  }

  const session = await response.json();
  assert.deepEqual(Object.keys(session).sort(), [
    "accessToken",
    "account",
    "expiresIn",
    "outcome",
  ]);
  assert.deepEqual(Object.keys(session.account).sort(), [
    "avatarUrl",
    "displayName",
    "email",
    "id",
    "role",
  ]);
  assert.equal(session.outcome, "signedIn");
  assert.equal(session.expiresIn, 600);
  assert.equal(session.account.role, "member");
  assert.match(
    session.account.id,
    /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i,
  );
  assert.equal(typeof session.account.displayName, "string");
  assert.equal(session.account.email, email);
  assert.ok(
    session.account.avatarUrl === null ||
      typeof session.account.avatarUrl === "string",
  );
  assert.ok(session.accessToken);
});
