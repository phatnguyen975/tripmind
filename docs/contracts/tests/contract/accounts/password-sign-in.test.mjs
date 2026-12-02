import assert from "node:assert/strict";
import test from "node:test";
import {
  assertResponse,
  liveRequest as requestAt,
} from "../openapi-response.mjs";

test("password sign-in implements the session contract", async () => {
  const path = "/accounts/session";
  const renewal = path + "/renewal";
  const origin = "http://127.0.0.1:5173";
  const email = "contract-member@example.test";
  const liveRequest = (requestPath, options) =>
    requestAt(requestPath, options, process.env.PASSWORD_SESSION_API_URL);
  const signIn = (password) =>
    liveRequest(path, {
      method: "POST",
      headers: { Origin: origin, "Content-Type": "application/json" },
      body: JSON.stringify({ email, password }),
    });

  const denied = await signIn("wrong-fixture");
  await assertResponse(path, "POST", denied, 401);
  assert.equal(denied.headers.get("content-type"), "application/problem+json");
  assert.equal(denied.headers.get("set-cookie"), null);
  assert.equal(
    (await denied.json()).type,
    "urn:tripmind:problem:sign-in-rejected",
  );

  const accepted = await signIn("contract-fixture");
  await assertResponse(path, "POST", accepted, 200);
  assert.equal(accepted.headers.get("cache-control"), "no-store");
  assert.equal(accepted.headers.get("access-control-allow-origin"), origin);
  const cookie = accepted.headers.get("set-cookie") ?? "";
  assert.ok(
    cookie.startsWith("tripmind_refresh="),
    "refresh cookie is present",
  );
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
  const session = await accepted.json();
  assert.equal(session.outcome, "signedIn");
  assert.equal(session.expiresIn, 600);
  assert.equal(session.account.role, "member");
  assert.ok(session.accessToken, "access token is present");

  const renew = (credential) =>
    liveRequest(renewal, {
      method: "POST",
      headers: { Origin: origin, Cookie: credential },
    });
  const revoke = (credential) =>
    liveRequest(path, {
      method: "DELETE",
      headers: { Origin: origin, Cookie: credential },
    });
  const credential = (response) =>
    (response.headers.get("set-cookie") ?? "").split(";")[0];

  const first = credential(accepted);
  const competing = await Promise.all([renew(first), renew(first)]);
  assert.deepEqual(competing.map((reply) => reply.status).sort(), [200, 401]);
  await Promise.all(
    competing.map((reply) =>
      assertResponse(renewal, "POST", reply, reply.status),
    ),
  );
  const successor = credential(competing.find((reply) => reply.status === 200));
  assert.ok(successor && successor !== first, "rotation replaces the cookie");
  assert.equal((await renew(successor)).status, 401);

  const fresh = await signIn("contract-fixture");
  assert.equal(fresh.status, 200);
  const other = await signIn("contract-fixture");
  assert.equal(other.status, 200);
  const original = credential(fresh);
  const [rotation, signedOut] = await Promise.all([
    renew(original),
    revoke(original),
  ]);
  assert.ok([200, 401].includes(rotation.status));
  await assertResponse(path, "DELETE", signedOut, 204);
  assert.ok(signedOut.headers.get("set-cookie").includes("Max-Age=0"));
  assert.equal((await revoke("")).status, 204);
  assert.equal((await renew(credential(rotation) || original)).status, 401);
  assert.equal((await renew(credential(other))).status, 200);

  for (let attempt = 0; attempt < 6; attempt++) {
    assert.equal((await signIn("wrong-fixture")).status, 401);
  }
  const throttled = await signIn("wrong-fixture");
  await assertResponse(path, "POST", throttled, 429);
  assert.ok(Number(throttled.headers.get("retry-after")) > 0);

  for (let attempt = 0; attempt < 24; attempt++) {
    assert.equal((await renew("")).status, 401);
  }
  const throttledRenewal = await renew("");
  await assertResponse(renewal, "POST", throttledRenewal, 429);
  assert.ok(Number(throttledRenewal.headers.get("retry-after")) > 0);
});
