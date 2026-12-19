// Seeds a running journey harness with the data of the manual keyboard and
// screen-reader checks in stop-feedback-integration-evidence.md.
//
//   node stop-feedback-manual-setup.mjs <apiUrl> <controlUrl> [accountsFile]
//
// The accounts are synthetic and live only as long as the harness. Their
// password is written to the accounts file and never printed.
import { randomUUID } from "node:crypto";
import { writeFileSync } from "node:fs";
import os from "node:os";
import path from "node:path";

const [apiUrl, controlUrl, accountsFile = defaultAccountsFile()] =
  process.argv.slice(2);
if (!apiUrl || !controlUrl) {
  console.error("Give the apiUrl and controlUrl that the harness printed.");
  process.exit(1);
}

function defaultAccountsFile() {
  return path.join(os.tmpdir(), `stop-feedback-accounts-${Date.now()}.txt`);
}

/** The date that many days from today in Vietnam. */
function tripDate(days) {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: "Asia/Ho_Chi_Minh",
  }).format(new Date(Date.now() + days * 24 * 60 * 60 * 1000));
}

async function send(base, method, route, { token, body, headers } = {}) {
  const res = await fetch(`${base}${route}`, {
    method,
    headers: {
      Origin: "http://127.0.0.1:4173",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(body ? { "Content-Type": "application/json" } : {}),
      ...headers,
    },
    body: body ? JSON.stringify(body) : undefined,
  });
  const text = await res.text();
  if (!res.ok) {
    throw new Error(`${method} ${route} answered ${res.status}: ${text}`);
  }
  return res.headers.get("Content-Type")?.includes("json")
    ? JSON.parse(text)
    : null;
}

const api = (method, route, options) => send(apiUrl, method, route, options);
const control = (method, route, options) =>
  send(controlUrl, method, route, options);

const password = `Tp!${randomUUID().slice(0, 10)}a1`;

async function account(displayName, role) {
  const email = `${displayName.toLowerCase()}-${randomUUID().slice(0, 8)}@example.test`;
  await control("POST", "/accounts/seed-member", {
    body: { email, displayName, password, role },
  });
  const { accessToken } = await api("POST", "/accounts/session", {
    body: { email, password },
  });
  return { email, role, token: accessToken };
}

const oneDay = (date) => ({
  days: [{ date, opensAtMinute: 480, closesAtMinute: 1260 }],
  startingPlaceId: "p017",
});

async function save(token, sessionId) {
  const evaluation = await api(
    "GET",
    `/planning-sessions/${sessionId}/evaluation`,
    { token },
  );
  const saved = await api("POST", "/schedules", {
    token,
    headers: { "Idempotency-Key": randomUUID() },
    body: {
      sessionId,
      inputRevision: evaluation.inputRevision,
      draftRevision: evaluation.draftRevision,
      estimateDigest: evaluation.estimateDigest,
    },
  });
  return saved.scheduleId;
}

/** A Manual Mode schedule with one visit to the post office. */
async function manualSchedule(token, scope) {
  const date = tripDate(2);
  const { sessionId } = await api("POST", "/planning-sessions", {
    token,
    body: { ...scope, ...oneDay(date) },
  });
  await api("PUT", `/planning-sessions/${sessionId}/draft`, {
    token,
    body: {
      draftRevision: 1,
      itinerary: [
        {
          date,
          stops: [{ placeId: "p014", startMinute: 540, endMinute: 585 }],
        },
      ],
    },
  });
  return save(token, sessionId);
}

async function report(token, scheduleId, reason) {
  const schedule = await api("GET", `/schedules/${scheduleId}`, { token });
  const filed = await api("POST", `/schedules/${scheduleId}/stop-reports`, {
    token,
    body: {
      revision: 1,
      stopId: schedule.itinerary[0].stops[0].stopId,
      reason,
    },
  });
  return filed.reportId;
}

async function runReaches(sessionId, state) {
  for (let attempt = 0; attempt < 200; attempt++) {
    const planning = await control(
      "GET",
      `/planning/sessions/state?sessionId=${sessionId}`,
    );
    const run = planning.runs.at(-1);
    if (run?.state === state) return run;
    await new Promise((resolve) => setTimeout(resolve, 150));
  }
  throw new Error(`the agent run did not reach ${state}`);
}

/**
 * An Agent Mode schedule whose scripted run first visits the museum during
 * its break, is refused by the checks and repairs the draft.
 */
async function agentSchedule(token) {
  const date = tripDate(3);
  const turns = (...list) =>
    control("POST", "/agent/model/turns", { body: { turns: list } });
  const places = [
    "p005",
    "p008",
    "p009",
    "p010",
    "p014",
    "p015",
    "p016",
    "p018",
    "p020",
    "p024",
  ];
  const draft = (start, end) => ({
    output: {
      stops: [
        { place: "p014", start: "09:00", end: "09:45" },
        { place: "p005", start, end },
      ].map((visit) => ({
        date,
        ...visit,
        items: [{ item: `${visit.place}-m1`, qty: 1, for: ["traveler-1"] }],
      })),
    },
  });

  await control("POST", "/agent/model/reset");
  const { sessionId } = await api("POST", "/planning-sessions", {
    token,
    body: {
      scope: "individual",
      individualBudgetVnd: 1_000_000,
      mode: "agent",
      ...oneDay(date),
    },
  });
  await turns({
    output: {
      candidates: places.map((place) => ({
        place,
        scores: [
          {
            member: "traveler-1",
            score: 8,
            rationale: "Địa điểm phù hợp với chuyến đi.",
          },
        ],
      })),
      dayFrame: [{ date, period: "morning", placeIds: [places[0]] }],
    },
  });
  const { runId } = await api(
    "POST",
    `/planning-sessions/${sessionId}/agent-runs`,
    {
      token,
      headers: { "Idempotency-Key": randomUUID() },
      body: { inputRevision: 1 },
    },
  );
  await runReaches(sessionId, "awaiting_confirmation");
  await turns(draft("11:00", "12:00"), draft("10:15", "11:15"));
  await api(
    "POST",
    `/planning-sessions/${sessionId}/agent-runs/${runId}/confirmation`,
    { token, body: { selectionRevision: 1 } },
  );
  await runReaches(sessionId, "completed");
  return { scheduleId: await save(token, sessionId), runId };
}

const linh = await account("Linh", "member");
const minh = await account("Minh", "member");
const admin = await account("Admin", "admin");

const { groupId } = await api("POST", "/groups", {
  token: linh.token,
  body: { name: "Saigon Weekend" },
});
const invitation = await api("POST", `/groups/${groupId}/invitation`, {
  token: linh.token,
});
await api("POST", "/group-invitations/acceptance", {
  token: minh.token,
  body: { token: invitation.token },
});
await api("PATCH", `/groups/${groupId}`, {
  token: linh.token,
  body: { groupBudgetVnd: 3_000_000 },
});
const shared = await manualSchedule(linh.token, { scope: "group", groupId });
await report(minh.token, shared, "closed");

// Enough reports that My Stop Reports and the queue offer "Show more".
const individual = { scope: "individual", individualBudgetVnd: 1_000_000 };
for (let i = 0; i < 6; i++) {
  const scheduleId = await manualSchedule(linh.token, individual);
  for (const reason of ["closed", "wrong_price", "too_far", "poor_fit"]) {
    await report(linh.token, scheduleId, reason);
  }
}
const agent = await agentSchedule(linh.token);
const agentReport = await report(linh.token, agent.scheduleId, "too_far");

const detail = await api("GET", `/admin/stop-reports/${agentReport}`, {
  token: admin.token,
});
if (!detail.runEvidence?.blockedViolations.length) {
  throw new Error("the agent report carries no blocked violation");
}

writeFileSync(
  accountsFile,
  [linh, minh, admin]
    .map(({ role, email }) => `${role}\t${email}`)
    .concat(`password (all accounts)\t${password}`, "")
    .join("\n"),
  { mode: 0o600, flag: "wx" },
);

const web = "http://127.0.0.1:4173";
console.log(`Accounts: ${accountsFile}
Group schedule: ${web}/schedules/${shared}
My Stop Reports: ${web}/stop-reports
Administrator queue: ${web}/admin/stop-reports
Agent run ID to filter by: ${agent.runId}
Agent report: ${web}/admin/stop-reports/${agentReport}`);
