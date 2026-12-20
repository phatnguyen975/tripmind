import assert from "node:assert/strict";
import test from "node:test";
import { assertProblem, call, fixture, options, paths } from "./support.mjs";

test(
  "AC-001/AC-002/AC-003: consent read, opt-in, idempotency, and opt-out",
  options,
  async () => {
    const initial = await call(paths.consent, { as: "LINH", status: 200 });
    assert.equal(initial.optedIn, false);
    assert.equal(initial.hasInterests, true);

    const optedIn = await call(paths.consent, {
      method: "PUT",
      as: "LINH",
      status: 200,
    });
    assert.equal(optedIn.optedIn, true);
    assert.ok(optedIn.optedInAt);

    const repeated = await call(paths.consent, {
      method: "PUT",
      as: "LINH",
      status: 200,
    });
    assert.equal(repeated.optedInAt, optedIn.optedInAt);

    const noInterests = await call(paths.consent, {
      method: "PUT",
      as: "CHI",
      status: 409,
    });
    assertProblem(noInterests, "matching-interests-required");

    const signedOut = await call(paths.consent, {
      method: "PUT",
      as: null,
      status: 401,
    });
    assertProblem(signedOut, "invalid-access-token");

    const business = await call(paths.consent, {
      method: "PUT",
      as: "BUSINESS",
      status: 403,
    });
    assertProblem(business, "access-denied");
  },
);

test(
  "AC-005/AC-007/AC-008/AC-009: candidates listing, pagination, and preconditions",
  options,
  async () => {
    const noConsent = await call(paths.candidates, { as: "BAO", status: 409 });
    assertProblem(noConsent, "matching-consent-required");

    const invalidLimit = await call(paths.candidates, {
      as: "LINH",
      query: "limit=11",
      status: 400,
    });
    assertProblem(invalidLimit, "invalid-matching-query");

    const page = await call(paths.candidates, {
      as: "LINH",
      query: "limit=1",
      status: 200,
    });
    assert.equal(page.items.length, 1);
    assert.equal(typeof page.items[0].matchScore, "number");
    assert.ok(page.items[0].email);
    assert.ok(Array.isArray(page.items[0].interestTags));
  },
);

test(
  "AC-018/AC-019/AC-022: blocks list, idempotent block/unblock, and non-disclosure",
  options,
  async () => {
    const minhId = fixture("MINH_ID");
    const businessId = fixture("BUSINESS_ID");
    const unknownId = "00000000-0000-4000-8000-000000009999";

    await call(paths.block, {
      method: "PUT",
      params: { memberId: minhId },
      as: "LINH",
      status: 201,
    });
    await call(paths.block, {
      method: "PUT",
      params: { memberId: minhId },
      as: "LINH",
      status: 200,
    });

    const blocks = await call(paths.blocks, { as: "LINH", status: 200 });
    assert.equal(blocks.items.length, 1);
    assert.equal(blocks.items[0].memberId, minhId);

    const selfBlock = await call(paths.block, {
      method: "PUT",
      params: { memberId: fixture("LINH_ID") },
      as: "LINH",
      status: 422,
    });
    assertProblem(selfBlock, "invalid-input");

    const bizBlock = await call(paths.block, {
      method: "PUT",
      params: { memberId: businessId },
      as: "LINH",
      status: 404,
    });
    assertProblem(bizBlock, "member-not-found");

    const unknownBlock = await call(paths.block, {
      method: "PUT",
      params: { memberId: unknownId },
      as: "LINH",
      status: 404,
    });
    assertProblem(unknownBlock, "member-not-found");

    await call(paths.block, {
      method: "DELETE",
      params: { memberId: minhId },
      as: "LINH",
      status: 204,
    });
  },
);

test(
  "AC-023/AC-024/AC-025: member reports, idempotency replay/conflict, and validation",
  options,
  async () => {
    const minhId = fixture("MINH_ID");
    const key = "11111111-1111-4111-8111-111111111111";

    const created = await call(paths.reports, {
      method: "POST",
      as: "LINH",
      headers: { "Idempotency-Key": key },
      body: { reportedMemberId: minhId, reason: "Fake profile" },
      status: 201,
    });
    assert.ok(created.reportId);

    const replayed = await call(paths.reports, {
      method: "POST",
      as: "LINH",
      headers: { "Idempotency-Key": key },
      body: { reportedMemberId: minhId, reason: "Fake profile" },
      status: 200,
    });
    assert.equal(replayed.reportId, created.reportId);

    const conflict = await call(paths.reports, {
      method: "POST",
      as: "LINH",
      headers: { "Idempotency-Key": key },
      body: { reportedMemberId: minhId, reason: "Harassment" },
      status: 409,
    });
    assertProblem(conflict, "idempotency-key-reused");

    const invalid = await call(paths.reports, {
      method: "POST",
      as: "LINH",
      headers: { "Idempotency-Key": "22222222-2222-4222-8222-222222222222" },
      body: { reportedMemberId: minhId, reason: "   " },
      status: 422,
    });
    assertProblem(invalid, "invalid-input");
  },
);

test(
  "AC-026/AC-027/AC-028: admin member reports read-only list and role denials",
  options,
  async () => {
    const reports = await call(paths.adminReports, {
      as: "ADMIN",
      query: `reportedMemberId=${fixture("MINH_ID")}`,
      status: 200,
    });
    assert.ok(reports.items.length >= 1);
    assert.equal("email" in reports.items[0].reporter, false);
    assert.equal("interestTags" in reports.items[0].reporter, false);

    const badQuery = await call(paths.adminReports, {
      as: "ADMIN",
      query: "reportedMemberId=not-a-uuid",
      status: 400,
    });
    assertProblem(badQuery, "invalid-member-report-query");

    const nonAdmin = await call(paths.adminReports, {
      as: "LINH",
      status: 403,
    });
    assertProblem(nonAdmin, "access-denied");
  },
);
