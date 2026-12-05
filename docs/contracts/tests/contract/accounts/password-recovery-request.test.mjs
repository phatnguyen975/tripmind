import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { assertResponse, liveRequest } from "../openapi-response.mjs";

const path = "/accounts/password-recovery";
const completionPath = "/accounts/password-recovery/completion";
const email = "recovery-member@example.test";
const origin = "http://127.0.0.1:5173";

const requestRecovery = (email) =>
  liveRequest(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ email }),
  });

test("password recovery acknowledges addresses uniformly and supports correction", async () => {
  const eligible = await requestRecovery(email);
  const unknown = await requestRecovery("unknown@example.test");
  for (const response of [eligible, unknown]) {
    await assertResponse(path, "POST", response, 202);
    assert.equal(response.headers.get("cache-control"), "no-store");
    assert.deepEqual(await response.json(), { outcome: "accepted" });
  }
  assert.equal(eligible.headers.get("set-cookie"), null);

  const message = await readFile(
    process.env.PASSWORD_RECOVERY_EMAIL_FILE,
    "utf8",
  );
  const token = message.match(
    /http:\/\/127\.0\.0\.1:5173\/reset-password\?token=([A-Za-z0-9_-]{43})/,
  )?.[1];
  assert.ok(token, "recovery email uses the confirmed web reset route");

  const invalidPassword = await liveRequest(completionPath, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ resetToken: token, newPassword: "NoDigits!" }),
  });
  await assertResponse(completionPath, "POST", invalidPassword, 422);
  const invalidProblem = await invalidPassword.json();
  assert.equal(invalidProblem.type, "urn:tripmind:problem:invalid-input");
  assert.equal(invalidProblem.errors[0].pointer, "/newPassword");

  const completed = await liveRequest(completionPath, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ resetToken: token, newPassword: "Replacement2!" }),
  });
  await assertResponse(completionPath, "POST", completed, 204);
  assert.equal(completed.headers.get("cache-control"), "no-store");
  assert.equal(await completed.text(), "");

  const signIn = (password) =>
    liveRequest(
      "/accounts/session",
      {
        method: "POST",
        headers: { Origin: origin, "Content-Type": "application/json" },
        body: JSON.stringify({ email, password }),
      },
      process.env.PASSWORD_SESSION_API_URL,
    );
  const oldPassword = await signIn("contract-fixture");
  await assertResponse("/accounts/session", "POST", oldPassword, 401);
  const replacementPassword = await signIn("Replacement2!");
  await assertResponse("/accounts/session", "POST", replacementPassword, 200);
});
