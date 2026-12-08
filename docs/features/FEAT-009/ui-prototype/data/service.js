const HOUR_MS = 60 * 60 * 1000;
const MINUTE_MS = 60 * 1000;
const INVITATION_TTL_MS = 72 * HOUR_MS;
const COOLDOWN_MS = 60 * 1000;
const WINDOW_24H_MS = 24 * HOUR_MS;
const MAX_24H_ISSUANCES = 5;

const INITIAL_NOW = Date.parse("2026-12-08T09:10:00Z");

export const DEMO_ACTORS = {
  admin: {
    id: "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
    role: "admin",
    status: "active",
    displayName: "Admin Minh",
    email: "admin.minh@tripmind.example",
    avatarUrl: null,
  },
  member: {
    id: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
    role: "member",
    status: "active",
    displayName: "Linh",
    email: "linh@tripmind.example",
    avatarUrl: null,
  },
  signedOut: null,
};

function makeInitialState() {
  return {
    nowMs: INITIAL_NOW,
    mailFail: false,
    storageFail: false,
    actorKey: "admin",
    customSession: null,
    otherEmails: ["linh@tripmind.example", "admin.minh@tripmind.example"],
    records: [
      {
        accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
        displayName: "Saigon Craft Coffee",
        email: "hello@saigoncraft.example",
        accountStatus: "pending_activation",
        createdAt: "2026-12-08T09:00:00Z",
        activatedAt: null,
        avatarUrl: null,
        issuanceTimes: ["2026-12-08T09:00:00Z"],
        latestInvitation: {
          id: "2a9b4c6d-1e3f-4a5b-8c7d-9e0f1a2b3c4d",
          token: "demo-live-token-saigon-craft",
          issuedAt: "2026-12-08T09:00:00Z",
          expiresAt: "2026-12-11T09:00:00Z",
          consumedAt: null,
          revokedAt: null,
          deliveryState: "sent",
          deliveryErrorCode: null,
          issuedByAdminId: DEMO_ACTORS.admin.id,
        },
      },
      {
        accountId: "9a1b2c3d-4e5f-4a6b-8c9d-0e1f2a3b4c5d",
        displayName: "District 1 Tea House",
        email: "tea@d1.example",
        accountStatus: "pending_activation",
        createdAt: "2026-12-08T08:30:00Z",
        activatedAt: null,
        avatarUrl: null,
        issuanceTimes: ["2026-12-08T08:30:00Z"],
        latestInvitation: {
          id: "3b0c5d7e-2f4a-4b6c-9d8e-0f1a2b3c4d5e",
          token: "demo-failed-mail-token",
          issuedAt: "2026-12-08T08:30:00Z",
          expiresAt: "2026-12-11T08:30:00Z",
          consumedAt: null,
          revokedAt: null,
          deliveryState: "failed",
          deliveryErrorCode: "provider_unavailable",
          issuedByAdminId: DEMO_ACTORS.admin.id,
        },
      },
      {
        accountId: "5d6e7f8a-1b2c-4d3e-9f0a-1b2c3d4e5f60",
        displayName: "Ben Thanh Roastery",
        email: "contact@benthanhroastery.example",
        accountStatus: "active",
        createdAt: "2026-12-06T10:00:00Z",
        activatedAt: "2026-12-06T12:15:00Z",
        avatarUrl: null,
        issuanceTimes: ["2026-12-06T10:00:00Z"],
        latestInvitation: {
          id: "4c1d6e8f-3a5b-4c7d-8e9f-1a2b3c4d5e6f",
          token: "demo-consumed-token",
          issuedAt: "2026-12-06T10:00:00Z",
          expiresAt: "2026-12-09T10:00:00Z",
          consumedAt: "2026-12-06T12:15:00Z",
          revokedAt: null,
          deliveryState: "sent",
          deliveryErrorCode: null,
          issuedByAdminId: DEMO_ACTORS.admin.id,
        },
      },
      {
        accountId: "8e9f0a1b-2c3d-4e5f-8a9b-0c1d2e3f4a5b",
        displayName: "Cholon Heritage Tours",
        email: "hello@cholontours.example",
        accountStatus: "pending_activation",
        createdAt: "2026-12-04T07:00:00Z",
        activatedAt: null,
        avatarUrl: null,
        issuanceTimes: ["2026-12-04T07:00:00Z"],
        latestInvitation: {
          id: "6e3f8a0b-5c7d-4e9f-8a1b-2c3d4e5f6a7b",
          token: "demo-expired-token",
          issuedAt: "2026-12-04T07:00:00Z",
          expiresAt: "2026-12-07T07:00:00Z",
          consumedAt: null,
          revokedAt: null,
          deliveryState: "sent",
          deliveryErrorCode: null,
          issuedByAdminId: DEMO_ACTORS.admin.id,
        },
      },
      {
        accountId: "3c4d5e6f-7a8b-4c9d-8e0f-1a2b3c4d5e6a",
        displayName: "Saigon River Cruise",
        email: "booking@rivercruise.example",
        accountStatus: "pending_activation",
        createdAt: "2026-12-05T09:00:00Z",
        activatedAt: null,
        avatarUrl: null,
        issuanceTimes: ["2026-12-05T09:00:00Z"],
        latestInvitation: {
          id: "7f4a9b1c-6d8e-4f0a-9b2c-3d4e5f6a7b8c",
          token: "demo-revoked-token",
          issuedAt: "2026-12-05T09:00:00Z",
          expiresAt: "2026-12-08T09:00:00Z",
          consumedAt: null,
          revokedAt: "2026-12-05T11:30:00Z",
          deliveryState: "sent",
          deliveryErrorCode: null,
          issuedByAdminId: DEMO_ACTORS.admin.id,
        },
      },
    ],
  };
}

let state = makeInitialState();
let seq = 100;

function nextUuid(prefix) {
  seq += 1;
  return `${prefix}-0000-4000-8000-${String(seq).padStart(12, "0")}`;
}

export function getState() {
  return state;
}

export function getActiveSession() {
  if (state.customSession) return state.customSession;
  return DEMO_ACTORS[state.actorKey] || null;
}

export function setActor(key) {
  state.customSession = null;
  state.actorKey = key;
}

export function setMailFail(v) {
  state.mailFail = v;
}

export function setStorageFail(v) {
  state.storageFail = v;
}

export function advanceClock(ms) {
  state.nowMs += ms;
}

export function resetPrototype() {
  state = makeInitialState();
}

export function effectiveInvitationStatus(inv, nowMs = state.nowMs) {
  if (inv.consumedAt) return "consumed";
  if (inv.revokedAt) return "revoked";
  if (nowMs >= Date.parse(inv.expiresAt)) return "expired";
  return "open";
}

export function computeReissueAvailableAt(rec, nowMs = state.nowMs) {
  if (rec.accountStatus !== "pending_activation") return null;
  const recent = rec.issuanceTimes
    .map((iso) => Date.parse(iso))
    .filter((t) => nowMs - t < WINDOW_24H_MS)
    .sort((a, b) => a - b);
  let nextMs = nowMs;
  if (recent.length > 0) {
    nextMs = Math.max(nextMs, recent[recent.length - 1] + COOLDOWN_MS);
  }
  if (recent.length >= MAX_24H_ISSUANCES) {
    nextMs = Math.max(nextMs, recent[0] + WINDOW_24H_MS);
  }
  return new Date(nextMs).toISOString();
}

function toSummary(rec) {
  const inv = rec.latestInvitation;
  return {
    accountId: rec.accountId,
    displayName: rec.displayName,
    email: rec.email,
    accountStatus: rec.accountStatus,
    createdAt: rec.createdAt,
    activatedAt: rec.activatedAt,
    reissueAvailableAt: computeReissueAvailableAt(rec),
    latestInvitation: {
      id: inv.id,
      status: effectiveInvitationStatus(inv),
      issuedAt: inv.issuedAt,
      expiresAt: inv.expiresAt,
      consumedAt: inv.consumedAt,
      revokedAt: inv.revokedAt,
      deliveryState: inv.deliveryState,
      deliveryErrorCode: inv.deliveryErrorCode,
      issuedByAdminId: inv.issuedByAdminId,
    },
    _demoToken: inv.token,
  };
}

function requireAdmin() {
  const actor = getActiveSession();
  if (!actor) {
    return {
      ok: false,
      status: 401,
      type: "urn:tripmind:problem:invalid-access-token",
    };
  }
  if (actor.role !== "admin" || actor.status !== "active") {
    return {
      ok: false,
      status: 403,
      type: "urn:tripmind:problem:access-denied",
    };
  }
  return { ok: true, actor };
}

export function listBusinessInvitations({
  accountStatus = "",
  invitationStatus = "",
  deliveryState = "",
  limit = 4,
  cursor = null,
} = {}) {
  const auth = requireAdmin();
  if (!auth.ok) return auth;

  const sorted = [...state.records].sort((a, b) => {
    const dt = Date.parse(b.createdAt) - Date.parse(a.createdAt);
    if (dt !== 0) return dt;
    return b.accountId.localeCompare(a.accountId);
  });

  const filtered = sorted
    .map(toSummary)
    .filter((item) =>
      !accountStatus ? true : item.accountStatus === accountStatus,
    )
    .filter((item) =>
      !invitationStatus
        ? true
        : item.latestInvitation.status === invitationStatus,
    )
    .filter((item) =>
      !deliveryState
        ? true
        : item.latestInvitation.deliveryState === deliveryState,
    );

  const offset = cursor ? Number(cursor) : 0;
  const items = filtered.slice(offset, offset + limit);
  const nextCursor =
    offset + limit < filtered.length ? String(offset + limit) : null;
  return { ok: true, status: 200, body: { items, nextCursor } };
}

export function createBusinessInvitation({ displayName, email }) {
  const auth = requireAdmin();
  if (!auth.ok) return auth;

  const trimmedName = (displayName || "").trim();
  const canonicalEmail = (email || "").trim().toLowerCase();
  const errors = [];
  if (!trimmedName) errors.push({ pointer: "/displayName", code: "required" });
  else if (trimmedName.length > 120)
    errors.push({ pointer: "/displayName", code: "tooLong" });
  if (!canonicalEmail || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(canonicalEmail))
    errors.push({ pointer: "/email", code: "invalid" });

  if (errors.length > 0) {
    return {
      ok: false,
      status: 422,
      type: "urn:tripmind:problem:invalid-input",
      errors,
    };
  }

  const conflict =
    state.otherEmails.includes(canonicalEmail) ||
    state.records.some((r) => r.email === canonicalEmail);
  if (conflict) {
    return {
      ok: false,
      status: 409,
      type: "urn:tripmind:problem:email-already-in-use",
    };
  }

  const nowIso = new Date(state.nowMs).toISOString();
  const expIso = new Date(state.nowMs + INVITATION_TTL_MS).toISOString();
  const newRec = {
    accountId: nextUuid("acc00000"),
    displayName: trimmedName,
    email: canonicalEmail,
    accountStatus: "pending_activation",
    createdAt: nowIso,
    activatedAt: null,
    avatarUrl: null,
    issuanceTimes: [nowIso],
    latestInvitation: {
      id: nextUuid("inv00000"),
      token: `demo-token-${seq}`,
      issuedAt: nowIso,
      expiresAt: expIso,
      consumedAt: null,
      revokedAt: null,
      deliveryState: state.mailFail ? "failed" : "sent",
      deliveryErrorCode: state.mailFail ? "provider_unavailable" : null,
      issuedByAdminId: auth.actor.id,
    },
  };
  state.records.unshift(newRec);
  return { ok: true, status: 201, body: toSummary(newRec) };
}

export function reissueBusinessInvitation(accountId) {
  const auth = requireAdmin();
  if (!auth.ok) return auth;

  const rec = state.records.find((r) => r.accountId === accountId);
  if (!rec) {
    return {
      ok: false,
      status: 404,
      type: "urn:tripmind:problem:business-account-not-found",
    };
  }
  if (rec.accountStatus !== "pending_activation") {
    return {
      ok: false,
      status: 409,
      type: "urn:tripmind:problem:business-account-not-pending",
    };
  }

  const availableAt = computeReissueAvailableAt(rec, state.nowMs);
  if (Date.parse(availableAt) > state.nowMs) {
    return {
      ok: false,
      status: 429,
      type: "urn:tripmind:problem:reissue-rate-limited",
      retryAvailableAt: availableAt,
    };
  }

  const nowIso = new Date(state.nowMs).toISOString();
  const expIso = new Date(state.nowMs + INVITATION_TTL_MS).toISOString();
  rec.issuanceTimes.push(nowIso);
  rec.latestInvitation = {
    id: nextUuid("inv00000"),
    token: `demo-token-${seq}`,
    issuedAt: nowIso,
    expiresAt: expIso,
    consumedAt: null,
    revokedAt: null,
    deliveryState: state.mailFail ? "failed" : "sent",
    deliveryErrorCode: state.mailFail ? "provider_unavailable" : null,
    issuedByAdminId: auth.actor.id,
  };
  return { ok: true, status: 200, body: toSummary(rec) };
}

export function revokeBusinessInvitation(accountId) {
  const auth = requireAdmin();
  if (!auth.ok) return auth;

  const rec = state.records.find((r) => r.accountId === accountId);
  if (!rec) {
    return {
      ok: false,
      status: 404,
      type: "urn:tripmind:problem:business-account-not-found",
    };
  }
  if (
    rec.accountStatus !== "pending_activation" ||
    effectiveInvitationStatus(rec.latestInvitation) !== "open"
  ) {
    return {
      ok: false,
      status: 409,
      type: "urn:tripmind:problem:business-invitation-not-open",
    };
  }
  rec.latestInvitation.revokedAt = new Date(state.nowMs).toISOString();
  return { ok: true, status: 200, body: toSummary(rec) };
}

export function previewBusinessInvitation(token) {
  if (!token) {
    return {
      ok: false,
      status: 422,
      type: "urn:tripmind:problem:invalid-input",
    };
  }
  const rec = state.records.find((r) => r.latestInvitation.token === token);
  if (!rec || rec.accountStatus !== "pending_activation") {
    return {
      ok: false,
      status: 422,
      type: "urn:tripmind:problem:business-invitation-unusable",
    };
  }
  const invStatus = effectiveInvitationStatus(rec.latestInvitation);
  if (invStatus === "expired") {
    return {
      ok: false,
      status: 422,
      type: "urn:tripmind:problem:business-invitation-expired",
    };
  }
  if (invStatus !== "open") {
    return {
      ok: false,
      status: 422,
      type: "urn:tripmind:problem:business-invitation-unusable",
    };
  }
  return {
    ok: true,
    status: 200,
    body: {
      displayName: rec.displayName,
      email: rec.email,
      expiresAt: rec.latestInvitation.expiresAt,
    },
  };
}

export function checkPasswordPolicy(password) {
  return {
    length: password.length >= 8 && password.length <= 128,
    upper: /[A-Z]/.test(password),
    lower: /[a-z]/.test(password),
    digit: /[0-9]/.test(password),
    special: /[^A-Za-z0-9\s]/.test(password),
  };
}

export function activateBusinessAccount({
  token,
  password,
  avatarFile,
  avatarDataUrl,
}) {
  const preview = previewBusinessInvitation(token);
  if (!preview.ok) return preview;

  const p = checkPasswordPolicy(password || "");
  if (!p.length || !p.upper || !p.lower || !p.digit || !p.special) {
    return {
      ok: false,
      status: 422,
      type: "urn:tripmind:problem:invalid-input",
      errors: [{ pointer: "/password", code: "weakPassword" }],
    };
  }

  if (avatarFile) {
    const allowed = ["image/jpeg", "image/png", "image/webp"];
    if (!allowed.includes(avatarFile.type)) {
      return {
        ok: false,
        status: 422,
        type: "urn:tripmind:problem:invalid-input",
        errors: [{ pointer: "/avatar", code: "invalid" }],
      };
    }
    if (avatarFile.size > 2 * 1024 * 1024) {
      return {
        ok: false,
        status: 413,
        type: "urn:tripmind:problem:payload-too-large",
      };
    }
    if (state.storageFail) {
      return {
        ok: false,
        status: 503,
        type: "urn:tripmind:problem:avatar-upload-unavailable",
      };
    }
  }

  const rec = state.records.find((r) => r.latestInvitation.token === token);
  const nowIso = new Date(state.nowMs).toISOString();
  rec.accountStatus = "active";
  rec.activatedAt = nowIso;
  rec.latestInvitation.consumedAt = nowIso;
  rec.avatarUrl = avatarDataUrl || null;

  const sessionAccount = {
    id: rec.accountId,
    role: "business",
    status: "active",
    displayName: rec.displayName,
    email: rec.email,
    avatarUrl: rec.avatarUrl,
  };
  state.customSession = sessionAccount;
  return {
    ok: true,
    status: 200,
    body: {
      outcome: "signedIn",
      accessToken: "demo-business-access-token",
      expiresIn: 600,
      account: sessionAccount,
    },
  };
}
