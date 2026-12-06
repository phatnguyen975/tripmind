// Simulated FEAT-003 backend. It follows the Groups operations in
// docs/contracts/paths/groups/ and returns their wire shapes and problem types.
// It is design-time evidence only: no network, no persistence, no real tokens.
import { ACCOUNTS, START, initialGroups, REVOKED_TOKEN } from "./fixtures.js";

const day = 86_400_000;
const MAX_MEMBERS = 20;
const MIN_VND = 1000;
const MAX_VND = 1_000_000_000;
const PAGE = 20;

const problem = (status, type, title, detail, extra = {}) => ({
  status,
  body: {
    type: `urn:tripmind:problem:${type}`,
    title,
    status,
    detail,
    ...extra,
  },
});
const ok = (status, body, headers = {}) => ({ status, body, headers });

function randomToken() {
  const bytes = crypto.getRandomValues(new Uint8Array(32));
  return btoa(String.fromCharCode(...bytes))
    .replace(/\+/g, "-")
    .replace(/\//g, "_")
    .replace(/=+$/, "");
}

export function createService() {
  let world;
  let nextMode = "normal";

  function reset() {
    const now = Date.parse(START);
    const accounts = new Map(ACCOUNTS.map((a) => [a.id, { ...a }]));
    const byName = new Map(ACCOUNTS.map((a) => [a.name, a.id]));
    const groups = new Map();
    const memberships = [];
    const invitations = [];
    for (const g of initialGroups()) {
      const organizer = byName.get(g.members[0].name);
      groups.set(g.id, {
        id: g.id,
        name: g.name,
        organizer,
        budget: g.budget,
        createdAt: g.createdAt,
      });
      for (const m of g.members) {
        memberships.push({
          groupId: g.id,
          accountId: byName.get(m.name),
          joinedAt: m.joinedAt,
          cap: m.cap,
        });
      }
      if (g.invitation) {
        invitations.push({
          token: g.invitation.token,
          groupId: g.id,
          createdAt: g.invitation.issuedAt,
          expiresAt: g.invitation.issuedAt + g.invitation.days * day,
          revokedAt: null,
        });
      }
    }
    invitations.push({
      token: REVOKED_TOKEN,
      groupId: "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51",
      createdAt: now - 4 * day,
      expiresAt: now + 3 * day,
      revokedAt: now - 2 * day,
    });
    world = { now, accounts, byName, groups, memberships, invitations };
    nextMode = "normal";
  }
  reset();

  const eligible = (accountId) => {
    const a = world.accounts.get(accountId);
    return Boolean(a && a.role === "member" && a.status === "active");
  };
  const membersOf = (groupId) =>
    world.memberships.filter((m) => m.groupId === groupId);
  const membership = (groupId, accountId) =>
    world.memberships.find(
      (m) => m.groupId === groupId && m.accountId === accountId,
    );

  function guard(actor) {
    if (!actor)
      return problem(
        401,
        "invalid-access-token",
        "A valid access credential is required",
        "Sign in again to continue.",
      );
    if (!eligible(actor))
      return problem(
        403,
        "access-denied",
        "Account is not eligible for this operation",
        "Your account cannot perform this action.",
      );
    return null;
  }
  const notFound = () =>
    problem(
      404,
      "group-not-found",
      "Group not found",
      "This group does not exist or you are not a member.",
    );
  const notOrganizer = () =>
    problem(
      403,
      "organizer-required",
      "Only the group organizer can do this",
      "Ask the group organizer to make this change.",
    );
  const unusable = () =>
    problem(
      404,
      "invitation-unusable",
      "This invitation link cannot be used",
      "Ask the group organizer for a new invitation link.",
    );
  const invalid = (errors) =>
    problem(
      422,
      "invalid-input",
      "Invalid request fields",
      "Correct the listed fields and try again.",
      { errors },
    );

  function sortedMembers(group) {
    return membersOf(group.id).sort((a, b) =>
      a.accountId === group.organizer
        ? -1
        : b.accountId === group.organizer
          ? 1
          : a.joinedAt - b.joinedAt || a.accountId.localeCompare(b.accountId),
    );
  }
  function limits(group, actor) {
    const caps = membersOf(group.id)
      .filter((m) => eligible(m.accountId) && m.cap !== null)
      .map((m) => m.cap);
    return {
      groupBudgetVnd: group.budget,
      myCapVnd: membership(group.id, actor)?.cap ?? null,
      effectiveCapVnd: caps.length ? Math.min(...caps) : null,
    };
  }
  function details(group, actor) {
    const members = sortedMembers(group).map((m) => ({
      memberId: m.accountId,
      displayName: world.accounts.get(m.accountId).name,
      isOrganizer: m.accountId === group.organizer,
      availableForTrips: eligible(m.accountId),
    }));
    return {
      groupId: group.id,
      name: group.name,
      isOrganizer: group.organizer === actor,
      memberCount: members.length,
      members,
      limits: limits(group, actor),
    };
  }
  function memberGroup(actor, groupId) {
    const denied = guard(actor);
    if (denied) return { denied };
    const group = world.groups.get(groupId);
    if (!group || !membership(groupId, actor)) return { denied: notFound() };
    return { group };
  }
  const trimName = (name) => (typeof name === "string" ? name.trim() : "");
  const validName = (name) => {
    const n = trimName(name);
    return n.length >= 1 && n.length <= 60;
  };
  const validAmount = (v) =>
    Number.isInteger(v) && v >= MIN_VND && v <= MAX_VND;
  const liveInvitation = (groupId) =>
    world.invitations.find(
      (i) => i.groupId === groupId && !i.revokedAt && world.now < i.expiresAt,
    );
  function usableInvitation(token) {
    const inv = world.invitations.find((i) => i.token === token);
    if (!inv || inv.revokedAt || world.now >= inv.expiresAt) return null;
    const group = world.groups.get(inv.groupId);
    if (!eligible(group.organizer)) return null;
    return { inv, group };
  }

  const ops = {
    listMyGroups(actor, { cursor } = {}) {
      const denied = guard(actor);
      if (denied) return denied;
      const mine = world.memberships
        .filter((m) => m.accountId === actor)
        .sort(
          (a, b) =>
            b.joinedAt - a.joinedAt || a.groupId.localeCompare(b.groupId),
        );
      const start = cursor ? Number(atob(cursor)) : 0;
      const page = mine.slice(start, start + PAGE).map((m) => {
        const g = world.groups.get(m.groupId);
        return {
          groupId: g.id,
          name: g.name,
          isOrganizer: g.organizer === actor,
          memberCount: membersOf(g.id).length,
        };
      });
      const next =
        start + PAGE < mine.length ? btoa(String(start + PAGE)) : null;
      return ok(200, { items: page, nextCursor: next });
    },
    createGroup(actor, { name }) {
      const denied = guard(actor);
      if (denied) return denied;
      if (!validName(name))
        return invalid([
          {
            pointer: "/name",
            code: "invalid",
            message: "Enter a group name of 1 to 60 characters.",
          },
        ]);
      const id = crypto.randomUUID();
      world.groups.set(id, {
        id,
        name: trimName(name),
        organizer: actor,
        budget: null,
        createdAt: world.now,
      });
      world.memberships.push({
        groupId: id,
        accountId: actor,
        joinedAt: world.now,
        cap: null,
      });
      return ok(201, details(world.groups.get(id), actor), {
        Location: `/groups/${id}`,
      });
    },
    getGroup(actor, groupId) {
      const { denied, group } = memberGroup(actor, groupId);
      return denied || ok(200, details(group, actor));
    },
    updateGroup(actor, groupId, body) {
      const { denied, group } = memberGroup(actor, groupId);
      if (denied) return denied;
      if (group.organizer !== actor) return notOrganizer();
      const errors = [];
      if ("name" in body && !validName(body.name))
        errors.push({
          pointer: "/name",
          code: "invalid",
          message: "Enter a group name of 1 to 60 characters.",
        });
      if ("groupBudgetVnd" in body && !validAmount(body.groupBudgetVnd))
        errors.push({
          pointer: "/groupBudgetVnd",
          code: "invalid",
          message: "Enter a whole amount from 1,000 to 1,000,000,000 VND.",
        });
      if (errors.length) return invalid(errors);
      if ("name" in body) group.name = trimName(body.name);
      if ("groupBudgetVnd" in body) group.budget = body.groupBudgetVnd;
      return ok(200, details(group, actor));
    },
    replaceMyGroupCap(actor, groupId, { personalCapVnd }) {
      const { denied, group } = memberGroup(actor, groupId);
      if (denied) return denied;
      if (personalCapVnd !== null && !validAmount(personalCapVnd))
        return invalid([
          {
            pointer: "/personalCapVnd",
            code: "invalid",
            message: "Enter a whole amount from 1,000 to 1,000,000,000 VND.",
          },
        ]);
      membership(groupId, actor).cap = personalCapVnd;
      return ok(200, { limits: limits(group, actor) });
    },
    getGroupTripParticipants(actor, groupId) {
      const { denied, group } = memberGroup(actor, groupId);
      if (denied) return denied;
      const members = sortedMembers(group);
      return ok(200, {
        eligibleParticipants: members
          .filter((m) => eligible(m.accountId))
          .map((m) => ({
            memberId: m.accountId,
            displayName: world.accounts.get(m.accountId).name,
            isOrganizer: m.accountId === group.organizer,
            selectedByDefault: true,
          })),
        unavailableMembers: members
          .filter((m) => !eligible(m.accountId))
          .sort((a, b) => a.joinedAt - b.joinedAt)
          .map((m) => ({
            memberId: m.accountId,
            displayName: world.accounts.get(m.accountId).name,
          })),
        limits: limits(group, actor),
      });
    },
    getGroupInvitationStatus(actor, groupId) {
      const { denied, group } = memberGroup(actor, groupId);
      if (denied) return denied;
      if (group.organizer !== actor) return notOrganizer();
      const live = liveInvitation(groupId);
      return ok(200, {
        live: Boolean(live),
        expiresAt: live ? new Date(live.expiresAt).toISOString() : null,
      });
    },
    issueGroupInvitation(actor, groupId, { expiresInDays = 7 } = {}) {
      const { denied, group } = memberGroup(actor, groupId);
      if (denied) return denied;
      if (group.organizer !== actor) return notOrganizer();
      if (![1, 7, 30].includes(expiresInDays))
        return invalid([
          {
            pointer: "/expiresInDays",
            code: "invalid",
            message: "Choose 1, 7 or 30 days.",
          },
        ]);
      for (const i of world.invitations)
        if (i.groupId === groupId && !i.revokedAt) i.revokedAt = world.now;
      const token = randomToken();
      const expiresAt = world.now + expiresInDays * day;
      world.invitations.push({
        token,
        groupId,
        createdAt: world.now,
        expiresAt,
        revokedAt: null,
      });
      return ok(201, { token, expiresAt: new Date(expiresAt).toISOString() });
    },
    revokeGroupInvitation(actor, groupId) {
      const { denied, group } = memberGroup(actor, groupId);
      if (denied) return denied;
      if (group.organizer !== actor) return notOrganizer();
      for (const i of world.invitations)
        if (i.groupId === groupId && !i.revokedAt) i.revokedAt = world.now;
      return ok(204, null);
    },
    previewGroupInvitation(actor, { token }) {
      const denied = guard(actor);
      if (denied) return denied;
      const found = usableInvitation(token);
      if (!found) return unusable();
      return ok(200, {
        groupName: found.group.name,
        memberCount: membersOf(found.group.id).length,
      });
    },
    acceptGroupInvitation(actor, { token }) {
      const denied = guard(actor);
      if (denied) return denied;
      const found = usableInvitation(token);
      if (!found) return unusable();
      const { group } = found;
      const headers = { Location: `/groups/${group.id}` };
      if (membership(group.id, actor))
        return ok(200, details(group, actor), headers);
      if (membersOf(group.id).length >= MAX_MEMBERS)
        return problem(
          409,
          "group-full",
          "This group is full",
          "A group can have at most 20 members.",
        );
      world.memberships.push({
        groupId: group.id,
        accountId: actor,
        joinedAt: world.now,
        cap: null,
      });
      return ok(201, details(group, actor), headers);
    },
  };

  const rateLimited = new Set([
    "previewGroupInvitation",
    "acceptGroupInvitation",
  ]);

  // Calls an operation with simulated latency and the selected next response.
  async function call(name, actor, ...args) {
    const mode = nextMode;
    if (mode === "error" || (mode === "rateLimited" && rateLimited.has(name)))
      nextMode = "normal";
    await new Promise((r) => setTimeout(r, mode === "slow" ? 1500 : 250));
    if (mode === "error")
      return problem(
        500,
        "internal-error",
        "The request could not be completed",
        "TripMind could not complete the request. Try again later.",
      );
    if (mode === "rateLimited" && rateLimited.has(name))
      return {
        ...problem(
          429,
          "rate-limited",
          "Try again later",
          "Wait before trying again.",
        ),
        headers: { "Retry-After": "30" },
      };
    return structuredClone(ops[name](actor, ...args));
  }

  return {
    call,
    reset,
    setMode(mode) {
      nextMode = mode;
    },
    get mode() {
      return nextMode;
    },
    get now() {
      return world.now;
    },
    accountId: (name) => world.byName.get(name),
    account: (id) => world.accounts.get(id),
    liveToken: (groupId) => liveInvitation(groupId)?.token ?? null,
    toggleSuspension(name) {
      const a = world.accounts.get(world.byName.get(name));
      a.status = a.status === "active" ? "suspended" : "active";
      return a.status;
    },
    advanceClock(days) {
      world.now += days * day;
    },
    fillGroup(groupId) {
      let n = membersOf(groupId).length;
      while (n < MAX_MEMBERS) {
        const id = crypto.randomUUID();
        world.accounts.set(id, {
          id,
          name: `Thành viên ${n + 1}`,
          role: "member",
          status: "active",
        });
        world.memberships.push({
          groupId,
          accountId: id,
          joinedAt: world.now + n,
          cap: null,
        });
        n += 1;
      }
    },
    manyGroups(name) {
      const actor = world.byName.get(name);
      for (let i = 1; i <= 25; i += 1) {
        const id = crypto.randomUUID();
        world.groups.set(id, {
          id,
          name: `Nhóm thử ${i}`,
          organizer: actor,
          budget: null,
          createdAt: world.now + i,
        });
        world.memberships.push({
          groupId: id,
          accountId: actor,
          joinedAt: world.now + i,
          cap: null,
        });
      }
    },
  };
}
