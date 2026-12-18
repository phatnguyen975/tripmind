import {
  INITIAL_ACCOUNTS,
  INITIAL_BLOCKS,
  INITIAL_REPORTS,
} from "./fixtures.js";

const UUID_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

function deepClone(v) {
  return JSON.parse(JSON.stringify(v));
}

function deterministicScore(tagsA, tagsB) {
  const setA = new Set(tagsA.map((t) => t.toLowerCase()));
  const setB = new Set(tagsB.map((t) => t.toLowerCase()));
  let overlap = 0;
  for (const t of setA) {
    if (setB.has(t)) overlap++;
  }
  const union = new Set([...setA, ...setB]).size || 1;
  const base = Math.round((overlap / union) * 65) + 28;
  return Math.min(98, Math.max(15, base));
}

export function createMatchingService() {
  let accounts = deepClone(INITIAL_ACCOUNTS);
  let blocks = deepClone(INITIAL_BLOCKS);
  let reports = deepClone(INITIAL_REPORTS);
  let serverMode = "normal";
  let failedOnceForKey = new Set();

  function reset() {
    accounts = deepClone(INITIAL_ACCOUNTS);
    blocks = deepClone(INITIAL_BLOCKS);
    reports = deepClone(INITIAL_REPORTS);
    serverMode = "normal";
    failedOnceForKey = new Set();
  }

  function setServerMode(mode) {
    serverMode = mode;
  }

  function getServerMode() {
    return serverMode;
  }

  function getAccountByKey(key) {
    return key ? (accounts[key] ?? null) : null;
  }

  function getAllAccounts() {
    return accounts;
  }

  function isBlockedPair(idA, idB) {
    return blocks.some(
      (b) =>
        (b.blockerId === idA && b.blockedId === idB) ||
        (b.blockerId === idB && b.blockedId === idA),
    );
  }

  function requireActiveMember(key) {
    const acc = getAccountByKey(key);
    if (!acc) return { ok: false, status: 401, type: "invalid-access-token" };
    if (acc.role !== "member" || acc.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    return { ok: true, account: acc };
  }

  function requireActiveAdmin(key) {
    const acc = getAccountByKey(key);
    if (!acc) return { ok: false, status: 401, type: "invalid-access-token" };
    if (acc.role !== "admin" || acc.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    return { ok: true, account: acc };
  }

  function updateInterests(accountKey, newTags) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    auth.account.interestTags = newTags;
    return { ok: true, status: 200, data: { interestTags: [...newTags] } };
  }

  function getConsent(accountKey) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    const acc = auth.account;
    return {
      ok: true,
      status: 200,
      data: {
        optedIn: Boolean(acc.optedInAt),
        optedInAt: acc.optedInAt,
        hasInterests: acc.interestTags.length > 0,
      },
    };
  }

  function optIn(accountKey) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    const acc = auth.account;
    if (!acc.optedInAt && acc.interestTags.length === 0) {
      return {
        ok: false,
        status: 409,
        type: "matching-interests-required",
      };
    }
    if (!acc.optedInAt) {
      acc.optedInAt = new Date().toISOString();
    }
    return getConsent(accountKey);
  }

  function optOut(accountKey) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    auth.account.optedInAt = null;
    return getConsent(accountKey);
  }

  function listCandidates(accountKey, { limit = 10, cursor = null } = {}) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    const requester = auth.account;
    if (!requester.optedInAt) {
      return { ok: false, status: 409, type: "matching-consent-required" };
    }
    if (requester.interestTags.length === 0) {
      return { ok: false, status: 409, type: "matching-interests-required" };
    }

    const eligible = Object.values(accounts)
      .filter(
        (c) =>
          c.id !== requester.id &&
          c.role === "member" &&
          c.status === "active" &&
          Boolean(c.optedInAt) &&
          c.interestTags.length > 0 &&
          !isBlockedPair(requester.id, c.id),
      )
      .sort((a, b) => {
        if (a.optedInAt !== b.optedInAt) {
          return b.optedInAt.localeCompare(a.optedInAt);
        }
        return b.id.localeCompare(a.id);
      });

    const startIdx = cursor ? Number.parseInt(cursor, 10) || 0 : 0;
    const pageRaw = eligible.slice(startIdx, startIdx + limit);
    const hasMore = startIdx + limit < eligible.length;
    const nextCursor = hasMore ? String(startIdx + limit) : null;

    if (pageRaw.length === 0) {
      return { ok: true, status: 200, data: { items: [], nextCursor: null } };
    }

    if (serverMode === "unavailable") {
      return { ok: false, status: 503, type: "matching-unavailable" };
    }

    let droppedDuringRecheck = false;
    let finalList = pageRaw;
    if (serverMode === "recheckDrop" && pageRaw.length > 1) {
      // Simulate first candidate opting out during the model call (BR-005, AC-013)
      const victim = pageRaw[0];
      victim.optedInAt = null;
      finalList = pageRaw.slice(1);
      droppedDuringRecheck = true;
      serverMode = "normal";
    }

    const items = finalList.map((c) => ({
      memberId: c.id,
      displayName: c.displayName,
      avatarUrl: c.avatarUrl,
      email: c.email,
      interestTags: [...c.interestTags],
      matchScore: deterministicScore(requester.interestTags, c.interestTags),
    }));

    return {
      ok: true,
      status: 200,
      droppedDuringRecheck,
      data: { items, nextCursor },
    };
  }

  function listBlocks(accountKey, { limit = 20, cursor = null } = {}) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    const requester = auth.account;

    const mine = blocks
      .filter((b) => b.blockerId === requester.id)
      .sort((a, b) => {
        if (a.blockedAt !== b.blockedAt) {
          return b.blockedAt.localeCompare(a.blockedAt);
        }
        return b.blockedId.localeCompare(a.blockedId);
      });

    const startIdx = cursor ? Number.parseInt(cursor, 10) || 0 : 0;
    const slice = mine.slice(startIdx, startIdx + limit);
    const nextCursor =
      startIdx + limit < mine.length ? String(startIdx + limit) : null;

    const byId = new Map(Object.values(accounts).map((a) => [a.id, a]));
    const items = slice.map((b) => {
      const target = byId.get(b.blockedId);
      return {
        memberId: b.blockedId,
        displayName: target ? target.displayName : "Member",
        avatarUrl: target ? target.avatarUrl : null,
        blockedAt: b.blockedAt,
      };
    });

    return { ok: true, status: 200, data: { items, nextCursor } };
  }

  function blockMember(accountKey, targetId) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    const requester = auth.account;
    if (!requester.optedInAt) {
      return { ok: false, status: 409, type: "matching-consent-required" };
    }
    if (targetId === requester.id) {
      return { ok: false, status: 422, type: "invalid-input" };
    }
    const target = Object.values(accounts).find(
      (a) => a.id === targetId && a.role === "member",
    );
    if (!target) {
      return { ok: false, status: 404, type: "member-not-found" };
    }
    const existing = blocks.find(
      (b) => b.blockerId === requester.id && b.blockedId === targetId,
    );
    if (existing) {
      return {
        ok: true,
        status: 200,
        data: {
          memberId: target.id,
          displayName: target.displayName,
          avatarUrl: target.avatarUrl,
          blockedAt: existing.blockedAt,
        },
      };
    }
    const entry = {
      blockerId: requester.id,
      blockedId: target.id,
      blockedAt: new Date().toISOString(),
    };
    blocks.unshift(entry);
    return {
      ok: true,
      status: 201,
      data: {
        memberId: target.id,
        displayName: target.displayName,
        avatarUrl: target.avatarUrl,
        blockedAt: entry.blockedAt,
      },
    };
  }

  function unblockMember(accountKey, targetId) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    const requester = auth.account;
    if (!requester.optedInAt) {
      return { ok: false, status: 409, type: "matching-consent-required" };
    }
    blocks = blocks.filter(
      (b) => !(b.blockerId === requester.id && b.blockedId === targetId),
    );
    return { ok: true, status: 204 };
  }

  function submitReport(
    accountKey,
    { reportedMemberId, reason, idempotencyKey },
  ) {
    const auth = requireActiveMember(accountKey);
    if (!auth.ok) return auth;
    const requester = auth.account;
    if (!requester.optedInAt) {
      return { ok: false, status: 409, type: "matching-consent-required" };
    }
    const trimmed = String(reason ?? "").trim();
    if (
      trimmed.length < 1 ||
      trimmed.length > 500 ||
      reportedMemberId === requester.id
    ) {
      return { ok: false, status: 422, type: "invalid-input" };
    }

    if (
      serverMode === "reportNetworkError" &&
      !failedOnceForKey.has(idempotencyKey)
    ) {
      failedOnceForKey.add(idempotencyKey);
      return { ok: false, status: 0, type: "network-error" };
    }

    const existing = reports.find(
      (r) => r.reporterId === requester.id && r.createKey === idempotencyKey,
    );
    if (existing) {
      if (
        existing.reportedAccountId !== reportedMemberId ||
        existing.reason !== trimmed
      ) {
        return { ok: false, status: 409, type: "idempotency-key-reused" };
      }
      return {
        ok: true,
        status: 200,
        data: {
          reportId: existing.reportId,
          reportedMemberId: existing.reportedAccountId,
          reason: existing.reason,
          reportedAt: existing.reportedAt,
        },
      };
    }

    const target = Object.values(accounts).find(
      (a) => a.id === reportedMemberId && a.role === "member",
    );
    if (!target) {
      return { ok: false, status: 404, type: "member-not-found" };
    }

    const created = {
      reportId: crypto.randomUUID(),
      reporterId: requester.id,
      reportedAccountId: target.id,
      reason: trimmed,
      reportedAt: new Date().toISOString(),
      createKey: idempotencyKey,
    };
    reports.unshift(created);
    return {
      ok: true,
      status: 201,
      data: {
        reportId: created.reportId,
        reportedMemberId: created.reportedAccountId,
        reason: created.reason,
        reportedAt: created.reportedAt,
      },
    };
  }

  function listAdminReports(
    accountKey,
    { reporterId = "", reportedMemberId = "", limit = 20, cursor = null } = {},
  ) {
    const auth = requireActiveAdmin(accountKey);
    if (!auth.ok) return auth;

    const rTrim = reporterId.trim();
    const mTrim = reportedMemberId.trim();
    if ((rTrim && !UUID_RE.test(rTrim)) || (mTrim && !UUID_RE.test(mTrim))) {
      return { ok: false, status: 400, type: "invalid-member-report-query" };
    }

    const filtered = reports
      .filter(
        (r) =>
          (!rTrim || r.reporterId === rTrim) &&
          (!mTrim || r.reportedAccountId === mTrim),
      )
      .sort((a, b) => {
        if (a.reportedAt !== b.reportedAt) {
          return b.reportedAt.localeCompare(a.reportedAt);
        }
        return b.reportId.localeCompare(a.reportId);
      });

    const startIdx = cursor ? Number.parseInt(cursor, 10) || 0 : 0;
    const slice = filtered.slice(startIdx, startIdx + limit);
    const nextCursor =
      startIdx + limit < filtered.length ? String(startIdx + limit) : null;

    const byId = new Map(Object.values(accounts).map((a) => [a.id, a]));
    const items = slice.map((r) => {
      const rep = byId.get(r.reporterId);
      const tgt = byId.get(r.reportedAccountId);
      return {
        reportId: r.reportId,
        reason: r.reason,
        reportedAt: r.reportedAt,
        reporter: {
          accountId: r.reporterId,
          displayName: rep ? rep.displayName : "Member",
        },
        reportedMember: {
          accountId: r.reportedAccountId,
          displayName: tgt ? tgt.displayName : "Member",
        },
      };
    });

    return { ok: true, status: 200, data: { items, nextCursor } };
  }

  return {
    reset,
    setServerMode,
    getServerMode,
    getAccountByKey,
    getAllAccounts,
    updateInterests,
    getConsent,
    optIn,
    optOut,
    listCandidates,
    listBlocks,
    blockMember,
    unblockMember,
    submitReport,
    listAdminReports,
  };
}
