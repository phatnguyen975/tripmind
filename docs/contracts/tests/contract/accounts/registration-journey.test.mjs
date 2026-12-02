import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { assertResponse, liveRequest } from "../openapi-response.mjs";

const origin = "http://127.0.0.1:5173";
const registrationPath = "/accounts/registrations";
const resendPath = registrationPath + "/resend";
const verificationPath = registrationPath + "/verification";
const sessionPath = "/accounts/session";
const renewalPath = sessionPath + "/renewal";

const requestJSON = (path, body, headers = {}) =>
  liveRequest(path, {
    method: "POST",
    headers: { Origin: origin, "Content-Type": "application/json", ...headers },
    body: JSON.stringify(body),
  });

const responseCookie = (response) =>
  (response.headers.get("set-cookie") ?? "").split(";")[0];

const assertSessionCookie = (response) => {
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
  return responseCookie(response);
};

test("registration activates, signs in, renews and signs out through HTTP", async () => {
  const email = "contract-registration@example.test";
  const initialPassword = "Initial1!Password";
  const activationPassword = "Activated2!Password";
  const registration = {
    displayName: "Contract Registration",
    email,
    password: initialPassword,
  };

  const invalidRole = await requestJSON(registrationPath, {
    ...registration,
    email: "privilege-injection@example.test",
    role: "admin",
  });
  await assertResponse(registrationPath, "POST", invalidRole, 422);
  assert.equal(invalidRole.headers.get("cache-control"), "no-store");
  assert.equal(invalidRole.headers.get("set-cookie"), null);
  const invalidRoleProblem = await invalidRole.json();
  assert.equal(invalidRoleProblem.type, "urn:tripmind:problem:invalid-input");
  assert.ok(
    invalidRoleProblem.errors.some((issue) => issue.pointer === "/role"),
  );

  const invalidPassword = await requestJSON(registrationPath, {
    ...registration,
    email: "weak-password@example.test",
    password: "weak",
  });
  await assertResponse(registrationPath, "POST", invalidPassword, 422);
  const invalidPasswordProblem = await invalidPassword.json();
  assert.ok(
    invalidPasswordProblem.errors.some(
      (issue) => issue.pointer === "/password",
    ),
  );

  const started = await requestJSON(registrationPath, registration);
  await assertResponse(registrationPath, "POST", started, 202);
  assert.equal(started.headers.get("cache-control"), "no-store");
  assert.equal(started.headers.get("access-control-allow-origin"), origin);
  assert.equal(started.headers.get("set-cookie"), null);
  const pending = await started.json();
  assert.equal(pending.outcome, "verificationRequired");
  assert.equal(pending.delivery, "unavailable");
  assert.ok(pending.registrationRef);
  assert.ok(Date.parse(pending.expiresAt));
  assert.ok(Date.parse(pending.resendAvailableAt));

  const signInBeforeActivation = await requestJSON(sessionPath, {
    email,
    password: initialPassword,
  });
  await assertResponse(sessionPath, "POST", signInBeforeActivation, 401);
  assert.equal(signInBeforeActivation.headers.get("set-cookie"), null);
  assert.equal(
    (await signInBeforeActivation.json()).type,
    "urn:tripmind:problem:sign-in-rejected",
  );

  const earlyResend = await requestJSON(resendPath, {
    registrationRef: pending.registrationRef,
  });
  await assertResponse(resendPath, "POST", earlyResend, 429);
  assert.equal(earlyResend.headers.get("cache-control"), "no-store");
  assert.ok(Number(earlyResend.headers.get("retry-after")) > 0);
  assert.equal(earlyResend.headers.get("set-cookie"), null);

  const duplicate = await requestJSON(registrationPath, {
    ...registration,
    email: email.toUpperCase(),
  });
  await assertResponse(registrationPath, "POST", duplicate, 409);
  assert.equal(duplicate.headers.get("cache-control"), "no-store");
  assert.equal(
    (await duplicate.json()).type,
    "urn:tripmind:problem:registration-unavailable",
  );

  const absentOrigin = await liveRequest(verificationPath, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      method: "password",
      registrationRef: pending.registrationRef,
      code: "123456",
      password: activationPassword,
    }),
  });
  await assertResponse(verificationPath, "POST", absentOrigin, 403);
  assert.equal(absentOrigin.headers.get("cache-control"), "no-store");
  assert.equal(absentOrigin.headers.get("set-cookie"), null);

  const waitMilliseconds = Date.parse(pending.resendAvailableAt) - Date.now();
  if (waitMilliseconds > 0) {
    await new Promise((resolve) => setTimeout(resolve, waitMilliseconds + 25));
  }
  const resent = await requestJSON(resendPath, {
    registrationRef: pending.registrationRef,
  });
  await assertResponse(resendPath, "POST", resent, 202);
  assert.equal(resent.headers.get("cache-control"), "no-store");
  assert.equal(resent.headers.get("set-cookie"), null);
  const replacement = await resent.json();
  assert.equal(replacement.outcome, "verificationRequired");
  assert.equal(replacement.delivery, "queued");
  assert.equal(replacement.registrationRef, pending.registrationRef);

  const codeFile = process.env.REGISTRATION_CODE_FILE;
  assert.ok(
    codeFile,
    "live-contract harness must provide test-owned OTP capture",
  );
  const code = (await readFile(codeFile, "utf8")).trim();
  assert.match(code, /^\d{6}$/);
  const wrongCode = code === "999999" ? "000000" : "999999";
  const denied = await requestJSON(verificationPath, {
    method: "password",
    registrationRef: pending.registrationRef,
    code: wrongCode,
    password: activationPassword,
  });
  await assertResponse(verificationPath, "POST", denied, 422);
  assert.equal(denied.headers.get("cache-control"), "no-store");
  assert.equal(denied.headers.get("set-cookie"), null);
  assert.equal(
    (await denied.json()).type,
    "urn:tripmind:problem:verification-rejected",
  );

  const activated = await requestJSON(verificationPath, {
    method: "password",
    registrationRef: pending.registrationRef,
    code,
    password: activationPassword,
  });
  await assertResponse(verificationPath, "POST", activated, 200);
  assert.equal(activated.headers.get("cache-control"), "no-store");
  assert.equal(activated.headers.get("access-control-allow-origin"), origin);
  const activatedCookie = assertSessionCookie(activated);
  const activationSession = await activated.json();
  assert.equal(activationSession.outcome, "signedIn");
  assert.equal(activationSession.account.role, "member");
  assert.equal(activationSession.account.displayName, registration.displayName);
  assert.ok(activationSession.accessToken);

  const replay = await requestJSON(verificationPath, {
    method: "password",
    registrationRef: pending.registrationRef,
    code,
    password: activationPassword,
  });
  await assertResponse(verificationPath, "POST", replay, 422);
  assert.equal(replay.headers.get("set-cookie"), null);
  assert.equal(
    (await replay.json()).type,
    "urn:tripmind:problem:verification-rejected",
  );

  const signedIn = await requestJSON(sessionPath, {
    email,
    password: activationPassword,
  });
  await assertResponse(sessionPath, "POST", signedIn, 200);
  assert.equal(signedIn.headers.get("cache-control"), "no-store");
  const signInCookie = assertSessionCookie(signedIn);
  assert.ok((await signedIn.json()).accessToken);

  const renewed = await liveRequest(renewalPath, {
    method: "POST",
    headers: { Origin: origin, Cookie: signInCookie },
  });
  await assertResponse(renewalPath, "POST", renewed, 200);
  assert.equal(renewed.headers.get("cache-control"), "no-store");
  const renewedCookie = assertSessionCookie(renewed);
  assert.notEqual(renewedCookie, signInCookie);
  assert.ok((await renewed.json()).accessToken);

  const signedOut = await liveRequest(sessionPath, {
    method: "DELETE",
    headers: { Origin: origin, Cookie: renewedCookie },
  });
  await assertResponse(sessionPath, "DELETE", signedOut, 204);
  assert.equal(signedOut.headers.get("cache-control"), "no-store");
  assert.match(signedOut.headers.get("set-cookie") ?? "", /Max-Age=0/);

  const afterSignOut = await liveRequest(renewalPath, {
    method: "POST",
    headers: { Origin: origin, Cookie: renewedCookie },
  });
  await assertResponse(renewalPath, "POST", afterSignOut, 401);
  assert.equal(afterSignOut.headers.get("set-cookie"), null);

  assert.ok(
    activatedCookie,
    "activation establishes the initial session cookie",
  );
});

test("verification failure budget survives HTTP retries and denies activation", async () => {
  const email = "contract-failure-budget@example.test";
  const started = await requestJSON(registrationPath, {
    displayName: "Failure Budget",
    email,
    password: "Initial1!Password",
  });
  await assertResponse(registrationPath, "POST", started, 202);
  const pending = await started.json();
  assert.equal(pending.delivery, "queued");

  const codeFile = process.env.REGISTRATION_CODE_FILE;
  assert.ok(
    codeFile,
    "live-contract harness must provide test-owned OTP capture",
  );
  const code = (await readFile(codeFile, "utf8")).trim();
  assert.match(code, /^\d{6}$/);
  const wrongCode = code === "999999" ? "000000" : "999999";
  for (let failure = 1; failure <= 5; failure++) {
    const denied = await requestJSON(verificationPath, {
      method: "password",
      registrationRef: pending.registrationRef,
      code: wrongCode,
      password: "Resupplied2!Password",
    });
    await assertResponse(verificationPath, "POST", denied, 422);
    assert.equal(denied.headers.get("cache-control"), "no-store");
    assert.equal(denied.headers.get("set-cookie"), null);
    const problem = await denied.json();
    assert.equal(problem.type, "urn:tripmind:problem:verification-rejected");
    assert.equal(problem.errors, undefined);
  }

  const correctAfterLimit = await requestJSON(verificationPath, {
    method: "password",
    registrationRef: pending.registrationRef,
    code,
    password: "Resupplied2!Password",
  });
  await assertResponse(verificationPath, "POST", correctAfterLimit, 422);
  assert.equal(correctAfterLimit.headers.get("set-cookie"), null);
  assert.equal(
    (await correctAfterLimit.json()).type,
    "urn:tripmind:problem:verification-rejected",
  );
});
