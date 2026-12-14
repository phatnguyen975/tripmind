// Synthetic scenario state. Wire shapes follow the canonical OpenAPI examples:
// docs/contracts/paths/planning/admin-agent-usage-limits.yaml,
// admin-agent-usage-limit.yaml, admin-agent-usage-limit-changes.yaml and
// agent-allowance.yaml. Times are UTC instants shown in Ho Chi Minh City time.

export const VIEWERS = {
  admin: {
    name: "Minh (admin)",
    role: "admin",
    accountId: "0c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f",
  },
  lan: { name: "Lan (member)", role: "member" },
  an: { name: "An (member)", role: "member" },
  binh: { name: "Bình (member)", role: "member" },
  business: { name: "Saigon Bites (business)", role: "business" },
  signedOut: { name: "Signed out", role: null },
};

export const GROUP_NAME = "Sài Gòn Cuối Tuần";

function settings(individual = 5, group = 10) {
  return {
    individual: {
      scope: "individual",
      dailyLimit: individual,
      defaultLimit: 5,
      isDefault: individual === 5,
      revision: individual === 5 ? 1 : 2,
      lastChangedAt: individual === 5 ? null : "2026-12-19T02:15:00Z",
    },
    group: {
      scope: "group",
      dailyLimit: group,
      defaultLimit: 10,
      isDefault: group === 10,
      revision: group === 10 ? 1 : 2,
      lastChangedAt: group === 10 ? null : "2026-12-19T03:00:00Z",
    },
  };
}

const HISTORY = [
  ["group", 8, 10, 4, "2026-12-18T09:00:00Z"],
  ["individual", 4, 5, 4, "2026-12-17T08:30:00Z"],
  ["group", 12, 8, 3, "2026-12-16T07:10:00Z"],
  ["individual", 6, 4, 3, "2026-12-15T10:45:00Z"],
  ["individual", 5, 6, 2, "2026-12-14T04:20:00Z"],
  ["group", 10, 12, 2, "2026-12-13T02:05:00Z"],
].map(([scope, previousLimit, newLimit, revision, changedAt], i) => ({
  changeId: `9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c${String(i).padStart(2, "0")}`,
  scope,
  previousLimit,
  newLimit,
  revision,
  changedAt,
  changedBy: {
    accountId: "0c1d2e3f-4a5b-4c6d-8e7f-9a0b1c2d3e4f",
    displayName: i % 2 ? "Minh" : "Thảo",
  },
}));

const NOW = "2026-12-20T08:30:00Z"; // 15:30 in Ho Chi Minh City

function base(overrides = {}) {
  return {
    now: NOW,
    viewer: "admin",
    route: "admin",
    settings: settings(),
    history: [],
    used: { lan: 0, an: 0, binh: 0, group: 0 },
    snapshotUsed: null,
    staleConflict: false,
    ...overrides,
  };
}

function withHistory(state) {
  const s = settings(5, 10);
  s.individual = {
    ...s.individual,
    isDefault: false,
    revision: 4,
    lastChangedAt: "2026-12-17T08:30:00Z",
  };
  s.group = {
    ...s.group,
    isDefault: false,
    revision: 4,
    lastChangedAt: "2026-12-18T09:00:00Z",
  };
  return { ...state, settings: s, history: HISTORY.map((h) => ({ ...h })) };
}

export const SCENARIOS = [
  { id: "S1", acs: "AC-001", make: () => base() },
  {
    id: "S2",
    acs: "AC-002, AC-004, AC-006, AC-007",
    make: () => withHistory(base()),
  },
  {
    id: "S3",
    acs: "AC-005",
    make: () => ({ ...withHistory(base()), staleConflict: true }),
  },
  { id: "S4", acs: "AC-021, AC-023", make: () => withHistory(base()) },
  { id: "S5", acs: "AC-003", make: () => base({ viewer: "lan" }) },
  {
    id: "S6",
    acs: "AC-009, AC-014",
    make: () =>
      base({
        viewer: "lan",
        route: "plan-individual",
        used: { lan: 3, an: 0, binh: 0, group: 4 },
      }),
  },
  {
    id: "S7",
    acs: "AC-024",
    make: () =>
      base({
        viewer: "lan",
        route: "plan-individual",
        used: { lan: 5, an: 0, binh: 0, group: 4 },
      }),
  },
  // Bình last read 1 shared run; An's start has since used it.
  {
    id: "S8",
    acs: "AC-010, AC-016",
    make: () =>
      base({
        viewer: "binh",
        route: "plan-group",
        used: { lan: 0, an: 0, binh: 2, group: 10 },
        snapshotUsed: 9,
      }),
  },
  {
    id: "S9",
    acs: "AC-023",
    make: () => {
      const s = base({
        viewer: "an",
        route: "plan-group",
        used: { lan: 0, an: 0, binh: 0, group: 0 },
      });
      s.settings.group = {
        ...s.settings.group,
        dailyLimit: 0,
        isDefault: false,
        revision: 2,
        lastChangedAt: "2026-12-20T01:00:00Z",
      };
      return s;
    },
  },
  {
    id: "S10",
    acs: "AC-012, AC-027",
    make: () =>
      base({
        viewer: "lan",
        route: "plan-individual",
        now: "2026-12-20T16:59:30Z",
        used: { lan: 5, an: 0, binh: 0, group: 0 },
      }),
  },
];
