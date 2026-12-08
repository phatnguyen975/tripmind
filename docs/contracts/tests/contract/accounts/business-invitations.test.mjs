import assert from "node:assert/strict";
import test from "node:test";
import { assertResponse, liveRequest } from "../openapi-response.mjs";

const origin = "http://127.0.0.1:5173";
const apiUrl = () => process.env.PASSWORD_SESSION_API_URL;

async function signIn(email, password) {
  const response = await liveRequest(
    "/accounts/session",
    {
      method: "POST",
      headers: { Origin: origin, "Content-Type": "application/json" },
      body: JSON.stringify({ email, password }),
    },
    apiUrl(),
  );
  assert.equal(response.status, 200);
  const body = await response.json();
  return body.accessToken;
}

test("business invitations endpoints enforce auth, denials, cache-control, and OpenAPI conformance", async () => {
  const adminToken = await signIn(
    "contract-admin@example.test",
    "contract-fixture",
  );
  const memberToken = await signIn(
    "contract-member@example.test",
    "contract-fixture",
  );

  // 1. GET /admin/business-invitations: 401 without token, 403 for member, 400 invalid query, 200 for admin
  const unauthList = await liveRequest(
    "/admin/business-invitations",
    { method: "GET", headers: { Origin: origin } },
    apiUrl(),
  );
  await assertResponse("/admin/business-invitations", "GET", unauthList, 401);
  assert.equal(unauthList.headers.get("cache-control"), "no-store");

  const memberList = await liveRequest(
    "/admin/business-invitations",
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${memberToken}` },
    },
    apiUrl(),
  );
  await assertResponse("/admin/business-invitations", "GET", memberList, 403);
  assert.equal(memberList.headers.get("cache-control"), "no-store");

  const badQueryList = await liveRequest(
    "/admin/business-invitations?accountStatus=invalid_status",
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  await assertResponse("/admin/business-invitations", "GET", badQueryList, 400);
  assert.equal(badQueryList.headers.get("cache-control"), "no-store");

  const adminList = await liveRequest(
    "/admin/business-invitations",
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  await assertResponse("/admin/business-invitations", "GET", adminList, 200);
  assert.equal(adminList.headers.get("cache-control"), "no-store");

  // 2. POST /admin/business-invitations: 422 invalid input, 409 existing email, 201 created
  const invalidCreate = await liveRequest(
    "/admin/business-invitations",
    {
      method: "POST",
      headers: {
        Origin: origin,
        Authorization: `Bearer ${adminToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ displayName: " ", email: "not-an-email" }),
    },
    apiUrl(),
  );
  await assertResponse(
    "/admin/business-invitations",
    "POST",
    invalidCreate,
    422,
  );
  assert.equal(invalidCreate.headers.get("cache-control"), "no-store");

  const conflictCreate = await liveRequest(
    "/admin/business-invitations",
    {
      method: "POST",
      headers: {
        Origin: origin,
        Authorization: `Bearer ${adminToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        displayName: "Existing Member",
        email: "contract-member@example.test",
      }),
    },
    apiUrl(),
  );
  await assertResponse(
    "/admin/business-invitations",
    "POST",
    conflictCreate,
    409,
  );
  assert.equal(conflictCreate.headers.get("cache-control"), "no-store");

  const created = await liveRequest(
    "/admin/business-invitations",
    {
      method: "POST",
      headers: {
        Origin: origin,
        Authorization: `Bearer ${adminToken}`,
        "Content-Type": "application/json",
      },
      body: JSON.stringify({
        displayName: "Contract Business",
        email: "contract-business@example.test",
      }),
    },
    apiUrl(),
  );
  await assertResponse("/admin/business-invitations", "POST", created, 201);
  assert.equal(created.headers.get("cache-control"), "no-store");
  const createdText = await created.text();
  assert.equal(createdText.includes("rawToken"), false);
  const createdBody = JSON.parse(createdText);
  const accountId = createdBody.accountId;
  assert.ok(accountId);

  // 3. POST /admin/business-invitations/{accountId}/reissue: 429 cooldown, 404 unknown
  const cooldownReissue = await liveRequest(
    `/admin/business-invitations/${accountId}/reissue`,
    {
      method: "POST",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  await assertResponse(
    "/admin/business-invitations/{accountId}/reissue",
    "POST",
    cooldownReissue,
    429,
  );
  assert.equal(cooldownReissue.headers.get("cache-control"), "no-store");

  const notFoundReissue = await liveRequest(
    "/admin/business-invitations/00000000-0000-0000-0000-000000000000/reissue",
    {
      method: "POST",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  await assertResponse(
    "/admin/business-invitations/{accountId}/reissue",
    "POST",
    notFoundReissue,
    404,
  );

  // 4. POST /admin/business-invitations/{accountId}/revocation: 200 revoked, 409 not open
  const revoked = await liveRequest(
    `/admin/business-invitations/${accountId}/revocation`,
    {
      method: "POST",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  await assertResponse(
    "/admin/business-invitations/{accountId}/revocation",
    "POST",
    revoked,
    200,
  );
  assert.equal(revoked.headers.get("cache-control"), "no-store");

  const conflictRevoke = await liveRequest(
    `/admin/business-invitations/${accountId}/revocation`,
    {
      method: "POST",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  await assertResponse(
    "/admin/business-invitations/{accountId}/revocation",
    "POST",
    conflictRevoke,
    409,
  );

  // 5. POST /business-invitations/preview: 422 unusable for unknown token
  const previewUnusable = await liveRequest(
    "/business-invitations/preview",
    {
      method: "POST",
      headers: { Origin: origin, "Content-Type": "application/json" },
      body: JSON.stringify({ token: "unknown-contract-token-value" }),
    },
    apiUrl(),
  );
  await assertResponse(
    "/business-invitations/preview",
    "POST",
    previewUnusable,
    422,
  );
  assert.equal(previewUnusable.headers.get("cache-control"), "no-store");

  // 6. POST /business-invitations/activation: 422 unusable for unknown token
  const form = new FormData();
  form.set("token", "unknown-contract-token-value");
  form.set("password", "ValidPass!2026");
  const activateUnusable = await liveRequest(
    "/business-invitations/activation",
    {
      method: "POST",
      headers: { Origin: origin },
      body: form,
    },
    apiUrl(),
  );
  await assertResponse(
    "/business-invitations/activation",
    "POST",
    activateUnusable,
    422,
  );
  assert.equal(activateUnusable.headers.get("cache-control"), "no-store");
});
