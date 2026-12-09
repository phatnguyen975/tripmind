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

test("account administration reads, denials, validation, and cache-control conform to OpenAPI", async () => {
  const adminToken = await signIn(
    "contract-admin@example.test",
    "contract-fixture",
  );
  const memberToken = await signIn(
    "contract-member@example.test",
    "contract-fixture",
  );
  const businessToken = await signIn(
    "contract-acct-business@example.test",
    "contract-fixture",
  );

  // 1. List: keyword search, exact email, role/status filters, cursor pagination, admin exclusion
  const searchRes = await liveRequest(
    "/admin/accounts?q=Saigon",
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  const searchBody = await searchRes.clone().json();
  await assertResponse("/admin/accounts", "GET", searchRes, 200);
  assert.equal(searchRes.headers.get("cache-control"), "no-store");
  assert.ok(
    searchBody.items.some(
      (i) => i.email === "contract-pending-biz@example.test",
    ),
  );
  assert.ok(searchBody.items.every((i) => i.role !== "admin"));

  const exactRes = await liveRequest(
    "/admin/accounts?q=contract-member@example.test",
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  const exactBody = await exactRes.clone().json();
  await assertResponse("/admin/accounts", "GET", exactRes, 200);
  assert.equal(exactBody.items[0].email, "contract-member@example.test");
  const memberId = exactBody.items[0].accountId;

  const page1Res = await liveRequest(
    "/admin/accounts?limit=2",
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  const page1Body = await page1Res.clone().json();
  await assertResponse("/admin/accounts", "GET", page1Res, 200);
  assert.equal(page1Body.items.length, 2);
  assert.ok(page1Body.nextCursor);
  assert.ok(page1Body.items.every((i) => i.role !== "admin"));

  const page2Res = await liveRequest(
    `/admin/accounts?limit=2&cursor=${encodeURIComponent(page1Body.nextCursor)}`,
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  const page2Body = await page2Res.clone().json();
  await assertResponse("/admin/accounts", "GET", page2Res, 200);
  assert.ok(page2Body.items.every((i) => i.role !== "admin"));

  const filterRes = await liveRequest(
    "/admin/accounts?role=member&status=suspended",
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  const filterBody = await filterRes.clone().json();
  await assertResponse("/admin/accounts", "GET", filterRes, 200);
  assert.ok(
    filterBody.items.some(
      (i) => i.email === "contract-suspended-member@example.test",
    ),
  );
  assert.ok(
    filterBody.items.every(
      (i) => i.role === "member" && i.status === "suspended",
    ),
  );

  const emptyRes = await liveRequest(
    "/admin/accounts?q=nonexistent-query-xyz-999",
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  const emptyBody = await emptyRes.clone().json();
  await assertResponse("/admin/accounts", "GET", emptyRes, 200);
  assert.deepEqual(emptyBody.items, []);

  // 2. Invalid list queries -> 400 invalid-managed-account-query
  for (const qs of [
    "role=admin",
    "status=deleted",
    "limit=0",
    "cursor=not-a-valid-cursor",
  ]) {
    const badRes = await liveRequest(
      `/admin/accounts?${qs}`,
      {
        method: "GET",
        headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
      },
      apiUrl(),
    );
    const badBody = await badRes.clone().json();
    await assertResponse("/admin/accounts", "GET", badRes, 400);
    assert.equal(badRes.headers.get("cache-control"), "no-store");
    assert.ok(badBody.type.includes("invalid-managed-account-query"));
  }

  // 3. Inspect managed member -> 200, no private fields
  const inspectRes = await liveRequest(
    `/admin/accounts/${memberId}`,
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  const inspectBody = await inspectRes.clone().json();
  await assertResponse("/admin/accounts/{accountId}", "GET", inspectRes, 200);
  assert.equal(inspectRes.headers.get("cache-control"), "no-store");
  assert.equal(inspectBody.accountId, memberId);
  assert.ok(inspectBody.signInMethods);
  assert.equal(typeof inspectBody.activeSessionCount, "number");
  assert.ok(Array.isArray(inspectBody.statusHistory));
  const rawInspect = JSON.stringify(inspectBody);
  assert.ok(!rawInspect.includes("interest_tags"));
  assert.ok(!rawInspect.includes("interestTags"));
  assert.ok(!rawInspect.includes("personalCap"));
  assert.ok(!rawInspect.includes("passwordHash"));
  assert.ok(!rawInspect.includes("providerSubject"));

  // 4. Auth denials: 401 signed out, 403 member/business
  const unauthRes = await liveRequest(
    "/admin/accounts",
    { method: "GET", headers: { Origin: origin } },
    apiUrl(),
  );
  await assertResponse("/admin/accounts", "GET", unauthRes, 401);
  assert.equal(unauthRes.headers.get("cache-control"), "no-store");

  for (const token of [memberToken, businessToken]) {
    const deniedList = await liveRequest(
      "/admin/accounts",
      {
        method: "GET",
        headers: { Origin: origin, Authorization: `Bearer ${token}` },
      },
      apiUrl(),
    );
    await assertResponse("/admin/accounts", "GET", deniedList, 403);
    assert.equal(deniedList.headers.get("cache-control"), "no-store");

    const deniedSuspend = await liveRequest(
      `/admin/accounts/${memberId}/suspension`,
      {
        method: "POST",
        headers: {
          Origin: origin,
          Authorization: `Bearer ${token}`,
          "Content-Type": "application/json",
        },
        body: JSON.stringify({ reason: "Denied attempt" }),
      },
      apiUrl(),
    );
    await assertResponse(
      "/admin/accounts/{accountId}/suspension",
      "POST",
      deniedSuspend,
      403,
    );
  }

  // 5. 404 for unknown UUID
  const missingId = "00000000-0000-0000-0000-000000000099";
  const notFoundRes = await liveRequest(
    `/admin/accounts/${missingId}`,
    {
      method: "GET",
      headers: { Origin: origin, Authorization: `Bearer ${adminToken}` },
    },
    apiUrl(),
  );
  await assertResponse("/admin/accounts/{accountId}", "GET", notFoundRes, 404);
  assert.equal(notFoundRes.headers.get("cache-control"), "no-store");

  // 6. 422 invalid-input for blank / >500-char reason
  for (const reason of ["   ", "x".repeat(501)]) {
    const badSuspend = await liveRequest(
      `/admin/accounts/${memberId}/suspension`,
      {
        method: "POST",
        headers: {
          Origin: origin,
          Authorization: `Bearer ${adminToken}`,
          "Content-Type": "application/json",
        },
        body: JSON.stringify({ reason }),
      },
      apiUrl(),
    );
    const body = await badSuspend.clone().json();
    await assertResponse(
      "/admin/accounts/{accountId}/suspension",
      "POST",
      badSuspend,
      422,
    );
    assert.equal(badSuspend.headers.get("cache-control"), "no-store");
    assert.ok(body.type.includes("invalid-input"));
  }
});
