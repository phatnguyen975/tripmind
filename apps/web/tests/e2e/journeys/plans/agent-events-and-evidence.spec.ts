import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  getModelKeyExposure,
  getModelState,
  proposalTurn,
  queueModelTurns,
  resetModel,
  toolRoundTurn,
  waitForRunState,
  type ModelTurn,
} from "../support/agentHarness.js";
import {
  getPlanningSessionState,
  seedMember,
  uniqueEmail,
  uniquePassword,
  type PlanningState,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  reviewPanel,
  saveScheduleFromPlanner,
  setStopStart,
  startPlanThroughForm,
  type JourneyPlace,
} from "../support/plannerPage.js";
import { tripDate } from "../support/planning.js";
import {
  apiAccessToken,
  backendLogCursor,
  groupsApi,
  MemberSessions,
  prepareGroup,
  readBackendLogsSince,
  seedAccount,
  type SyntheticAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);

/** Indoor, so no forecast reaches its checks; closed from 11:30 to 13:30. */
const womensMuseum: JourneyPlace = {
  id: "p005",
  name: "Bảo tàng Phụ nữ Nam Bộ",
  search: "Phụ nữ Nam Bộ",
};

/** The events of one edit that breaks a rule and one that mends it. */
const EVENT_KINDS = [
  "planning_started",
  "draft_edited",
  "draft_edited",
  "violations_observed",
  "draft_edited",
  "save_accepted",
];

/** A generated schedule of the post office, then the museum from `start`. */
function draft(start: string, end: string, travelers: string[]): ModelTurn {
  return {
    output: {
      stops: [
        { place: "p014", start: "09:00", end: "09:45" },
        { place: "p005", start, end },
      ].map((visit) => ({
        date,
        ...visit,
        items: [{ item: `${visit.place}-m1`, qty: 1, for: travelers }],
      })),
    },
  };
}

const validDraft = (travelers: string[]) => draft("10:15", "11:15", travelers);
/** The museum closes at 11:30, so this visit runs into its break. */
const closedDraft = (travelers: string[]) => draft("11:00", "12:00", travelers);

/**
 * Takes an open Agent plan through its proposal and generation and returns the
 * state of the run once it reaches `outcome`.
 */
async function generate(
  page: Page,
  sessionId: string,
  travelers: string[],
  drafts: ModelTurn[],
  outcome = "completed",
): Promise<PlanningState> {
  await queueModelTurns(
    toolRoundTurn(travelers),
    proposalTurn({ date, travelers }),
  );
  await page.getByRole("button", { name: "Tìm địa điểm" }).click();
  await waitForRunState(sessionId, "awaiting_confirmation");
  await page.goto(`/plans/${sessionId}/agent`);
  await queueModelTurns(...drafts);
  await page.getByRole("button", { name: "Xác nhận và tạo lịch" }).click();
  const state = await waitForRunState(sessionId, outcome);
  return state;
}

/** Every event carries the session's mode and a server time, in order. */
function expectComparableEvents(
  state: PlanningState,
  mode: "agent" | "manual",
  from: number,
  to: number,
) {
  const events = state.events;
  expect(events.map((event) => event.kind)).toEqual(EVENT_KINDS);
  expect(events.map((event) => event.sequenceNo)).toEqual([1, 2, 3, 4, 5, 6]);
  expect(events.map((event) => event.mode)).toEqual(Array(6).fill(mode));
  expect(events[3]!.detail).toEqual({ codes: ["travelGap"] });
  const times = events.map((event) => Date.parse(event.occurredAt));
  expect(times.every((time) => !Number.isNaN(time))).toBe(true);
  expect(times).toEqual([...times].sort((a, b) => a - b));
  expect(times[0]).toBeGreaterThanOrEqual(from - 2000);
  expect(times.at(-1)).toBeLessThanOrEqual(to + 2000);
}

/** A member whose profile holds values that no model or log needs. */
async function seedProfile(
  name: string,
): Promise<SyntheticAccount & { avatarUrl: string; googleSub: string }> {
  const email = uniqueEmail(name.toLowerCase());
  const password = uniquePassword();
  const avatarUrl = `https://example.test/avatar/${randomUUID()}.png`;
  const googleSub = `google-${randomUUID()}`;
  const { accountId } = await seedMember({
    email,
    displayName: name,
    password,
    avatarUrl,
    googleSub,
  });
  return {
    accountId,
    email,
    password,
    displayName: name,
    role: "member",
    avatarUrl,
    googleSub,
  };
}

/** The structured run evidence among the log lines. */
function runEvidence(log: string) {
  return log
    .split("\n")
    .filter((line) => line.includes('msg="Agent run evidence"'))
    .map((line) => ({
      runId: /\brun_id=(\S+)/.exec(line)?.[1] ?? "",
      kind: /\bkind=(\S+)/.exec(line)?.[1] ?? "",
      outcome: /\boutcome=(\S+)/.exec(line)?.[1] ?? "",
      tool: /\btool=(\S+)/.exec(line)?.[1] ?? "",
    }));
}

test.describe("Comparable planning events and sanitized run evidence (FEAT-006-T12.8)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await sessions.closeAll();
  });

  test("T12.8-AC-01: an Agent and a Manual session record the same events from opening to a valid Save", async () => {
    const startedAt = Date.now();

    const manual = await sessions.open(await seedAccount("Minh"));
    const manualId = await startPlanThroughForm(manual.page, {
      date,
      startingPlace: PLACES.postOffice,
    });
    await addStopThroughPicker(manual.page, manualId, PLACES.postOffice);
    // The museum follows the post office at once: a travel gap.
    await addStopThroughPicker(manual.page, manualId, womensMuseum);
    await expect(
      reviewPanel(manual.page).locator('[data-tone="violation"]'),
    ).toHaveCount(1);
    await setStopStart(manual.page, manualId, womensMuseum, "10:30");
    await saveScheduleFromPlanner(manual.page);

    const agent = await sessions.open(await seedAccount("Linh"));
    const agentId = await startPlanThroughForm(agent.page, {
      agent: true,
      date,
      startingPlace: PLACES.postOffice,
    });
    await generate(
      agent.page,
      agentId,
      ["traveler-1"],
      [validDraft(["traveler-1"])],
    );
    await agent.page.goto(`/plans/${agentId}`);
    // One edit that holds, one that opens a travel gap and the fix.
    await setStopStart(agent.page, agentId, womensMuseum, "10:30");
    await setStopStart(agent.page, agentId, womensMuseum, "09:45");
    await expect(
      reviewPanel(agent.page).locator('[data-tone="violation"]'),
    ).toHaveCount(1);
    await setStopStart(agent.page, agentId, womensMuseum, "10:30");
    await saveScheduleFromPlanner(agent.page);
    const endedAt = Date.now();

    expectComparableEvents(
      (await getPlanningSessionState(manualId))!,
      "manual",
      startedAt,
      endedAt,
    );
    expectComparableEvents(
      (await getPlanningSessionState(agentId))!,
      "agent",
      startedAt,
      endedAt,
    );
  });

  test("T12.8-AC-02 & AC-03: run evidence correlates by run ID and holds no personal data or credential", async () => {
    test.slow();
    // Distinctive names, so a name found in a log line cannot be a common word.
    const tag =
      randomUUID()
        .replace(/[^a-f]/g, "")
        .slice(0, 6) + "x";
    const [linh, minh] = await Promise.all([
      seedProfile(`Linh${tag}`),
      seedProfile(`Minh${tag}`),
    ]);
    const members = [linh, minh];
    const caps = [912_347, 734_561];
    const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
      minh,
    ]);
    const budget = await groupsApi(
      tokens.get(linh.accountId)!,
      "PATCH",
      `/groups/${groupId}`,
      { groupBudgetVnd: 3_000_000 },
    );
    expect(budget.status).toBe(200);
    for (const [index, member] of members.entries()) {
      const set = await groupsApi(
        tokens.get(member.accountId)!,
        "PUT",
        `/groups/${groupId}/my-cap`,
        { personalCapVnd: caps[index] },
      );
      expect(set.status).toBe(200);
    }

    // Everything written to the backend log from here on counts.
    const cursor = await backendLogCursor();
    const accessTokens = new Set([
      ...tokens.values(),
      await apiAccessToken(minh),
    ]);
    const openSession = async (member: SyntheticAccount) => {
      const { page } = await sessions.open(member);
      page.on("request", (request) => {
        const sent = request.headers()["authorization"];
        if (sent) accessTokens.add(sent.replace("Bearer ", ""));
      });
      return page;
    };

    // A group run that repairs one closed visit, then is saved.
    const travelers = ["traveler-1", "traveler-2"];
    const groupPage = await openSession(linh);
    const groupSessionId = await startPlanThroughForm(groupPage, {
      agent: true,
      groupName: "Saigon Weekend",
      date,
    });
    const repaired = await generate(groupPage, groupSessionId, travelers, [
      closedDraft(travelers),
      validDraft(travelers),
    ]);
    const repairedRun = repaired.runs[0]!;
    expect(repairedRun.repairRounds).toBe(1);
    await groupPage.goto(`/plans/${groupSessionId}`);
    await saveScheduleFromPlanner(groupPage);
    const saved = (await getPlanningSessionState(groupSessionId))!;

    // An individual run that uses both repairs and stays closed.
    const alone = ["traveler-1"];
    const alonePage = await openSession(minh);
    const aloneId = await startPlanThroughForm(alonePage, {
      agent: true,
      date,
    });
    const limited = await generate(
      alonePage,
      aloneId,
      alone,
      [closedDraft(alone), closedDraft(alone), closedDraft(alone)],
      "limited/repairLimit",
    );
    const limitedRun = limited.runs[0]!;

    const log = await readBackendLogsSince(cursor);
    const evidence = runEvidence(log);

    await test.step("AC-02: each run's events carry its ID, and Save names the run", async () => {
      expect(new Set(evidence.map((event) => event.runId))).toEqual(
        new Set([repairedRun.runId, limitedRun.runId]),
      );
      for (const runId of [repairedRun.runId, limitedRun.runId]) {
        const own = evidence.filter((event) => event.runId === runId);
        const dispatched = own.filter((event) => event.kind === "dispatch");
        // A dispatch that names no tool is a model call.
        expect(dispatched.some((event) => event.tool === "")).toBe(true);
        for (const tool of ["get_profile", "compute_cost", "validate_plan"]) {
          expect(dispatched.map((event) => event.tool)).toContain(tool);
        }
        expect(own.map((event) => event.outcome)).toContain("repairingDraft");
      }
      expect(
        evidence
          .filter((event) => event.outcome === "repairLimit")
          .map((event) => event.runId),
      ).toContain(limitedRun.runId);
      expect(saved.schedules[0]!.revisions[0]!.originatingRunId).toBe(
        repairedRun.runId,
      );
    });

    await test.step("AC-03: neither the model requests nor the log hold personal data or credentials", async () => {
      const { requests } = await getModelState();
      const bodies = requests.map((request) => request.body).join("\n");
      // Both stages of both runs were captured, with the profiles read.
      expect(requests.length).toBeGreaterThanOrEqual(9);
      expect(bodies).toContain("traveler-2");
      expect(accessTokens.size).toBeGreaterThan(2);

      const hidden = [
        ...members.flatMap((member) => [
          member.displayName,
          member.email,
          encodeURIComponent(member.email),
          member.avatarUrl,
          member.googleSub,
        ]),
        ...accessTokens,
      ];
      const holdsNone = (label: string, text: string, values: string[]) => {
        const lower = text.toLowerCase();
        for (const value of values) {
          expect(
            lower.includes(value.toLowerCase()),
            `${label} holds hidden value ${values.indexOf(value)}`,
          ).toBe(false);
        }
        for (const cap of caps) {
          expect(text).not.toMatch(new RegExp(`(?<![0-9])${cap}(?![0-9])`));
        }
      };
      // The model knows travelers by run-local references only.
      holdsNone("a model request", bodies, [
        ...hidden,
        groupId,
        ...members.map((member) => member.accountId),
      ]);
      holdsNone("the backend log", log, hidden);
      expect(await getModelKeyExposure()).toEqual({
        received: true,
        inRequests: false,
        inLogs: false,
      });
    });
  });
});
