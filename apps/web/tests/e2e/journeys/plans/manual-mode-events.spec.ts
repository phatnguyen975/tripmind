import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  getPlanningSessionState,
  type PlanningEventRow,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  reviewPanel,
  saveScheduleFromPlanner,
  setStopStart,
  startPlanThroughForm,
} from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  backendLogCursor,
  groupsApi,
  MemberSessions,
  prepareGroup,
  readBackendLogsSince,
  seedAccount,
} from "../support/travelGroups.js";

/**
 * The scripted Manual Mode journey: start at the post office, add it as the
 * first stop (no travel needed), add the palace right after it (a travel gap),
 * move the palace to 11:00 (the fix) and save.
 */
async function scriptedJourney(page: Page, date: string, groupName?: string) {
  const sessionId = await startPlanThroughForm(page, {
    date,
    groupName,
    startingPlace: PLACES.postOffice,
  });
  await addStopThroughPicker(page, sessionId, PLACES.postOffice);
  await addStopThroughPicker(page, sessionId, PLACES.palace);
  await expect(
    reviewPanel(page).locator('[data-tone="violation"]'),
  ).toHaveCount(1);
  return sessionId;
}

/** Whether the text holds the whole number, not part of a longer one. */
function holdsNumber(text: string, value: number): boolean {
  return new RegExp(`(?<![0-9])${value}(?![0-9])`).test(text);
}

test.describe("Manual Mode events and planning telemetry confidentiality (FEAT-004-T11.6)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T11.6-AC-01: the events record the start, both edits, the travel-gap violation, the fix and the accepted Save in order", async () => {
    const linh = await seedAccount("Linh");
    const { page } = await sessions.open(linh);
    const startedAt = Date.now();

    const sessionId = await scriptedJourney(page, tripDate(2));
    // The palace follows the post office at once; moving it to 11:00 leaves
    // time to travel between them.
    await setStopStart(page, sessionId, PLACES.palace, "11:00");
    await expect(
      reviewPanel(page).getByText("Không có vấn đề nào"),
    ).toBeVisible();
    await saveScheduleFromPlanner(page);
    const endedAt = Date.now();

    const state = await getPlanningSessionState(sessionId);
    expect(state?.session).toMatchObject({
      creatorId: linh.accountId,
      groupId: null,
      mode: "manual",
      state: "saved",
    });
    const events = state?.events ?? [];
    expect(events.map((event: PlanningEventRow) => event.kind)).toEqual([
      "planning_started",
      "draft_edited",
      "draft_edited",
      "violations_observed",
      "draft_edited",
      "save_accepted",
    ]);
    expect(events.map((event) => event.sequenceNo)).toEqual([1, 2, 3, 4, 5, 6]);

    // The violation names the rule and nothing else; the other events carry
    // no detail.
    expect(events[3]?.detail).toEqual({ codes: ["travelGap"] });
    for (const index of [0, 1, 2, 4, 5]) {
      expect(events[index]?.detail, `event ${index + 1}`).toEqual({});
    }

    // Server times never go back, and they fall inside the journey.
    const times = events.map((event) => Date.parse(event.occurredAt));
    expect(times.every((time) => !Number.isNaN(time))).toBe(true);
    expect(times).toEqual([...times].sort((a, b) => a - b));
    expect(times[0]).toBeGreaterThanOrEqual(startedAt - 2000);
    expect(times.at(-1)).toBeLessThanOrEqual(endedAt + 2000);
    // The first event is the start of the measurement: the session's creation.
    expect(
      Math.abs(times[0]! - Date.parse(state?.session.createdAt ?? "")),
    ).toBeLessThan(2000);
    // Saving came after the fix, which came after the violation.
    expect(times[5]! - times[0]!).toBeGreaterThan(0);

    // Each event points at the revisions it refers to: every edit advances
    // the draft, the violation belongs to the edit before it, and the
    // accepted Save names the final draft.
    const drafts = events.map((event) => event.draftRevision);
    expect(drafts[2]).toBeGreaterThan(drafts[1]!);
    expect(drafts[3]).toBe(drafts[2]);
    expect(drafts[4]).toBeGreaterThan(drafts[3]!);
    expect(drafts[5]).toBe(drafts[4]);
    expect(drafts[5]).toBe(state?.session.draftRevision);
  });

  test("T11.6-AC-02: no planning event and no retained backend log line holds a member name, an email address or a cap", async () => {
    // Distinctive names, so a name found in a log line cannot be a common word.
    const tag =
      randomUUID()
        .replace(/[^a-f]/g, "")
        .slice(0, 6) + "x";
    const [linh, minh, an, bao] = await Promise.all([
      seedAccount(`Linh${tag}`),
      seedAccount(`Minh${tag}`),
      seedAccount(`An${tag}`),
      seedAccount(`Bao${tag}`),
    ]);
    const caps = [912_347, 734_561];
    const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
      minh,
      an,
    ]);
    const token = (member: { accountId: string }) =>
      tokens.get(member.accountId) ?? "";
    expect(
      (
        await groupsApi(token(linh), "PATCH", `/groups/${groupId}`, {
          groupBudgetVnd: 3_000_000,
        })
      ).status,
    ).toBe(200);
    for (const [member, cap] of [
      [minh, caps[0]],
      [an, caps[1]],
    ] as const) {
      const set = await groupsApi(
        token(member),
        "PUT",
        `/groups/${groupId}/my-cap`,
        { personalCapVnd: cap },
      );
      expect(set.status).toBe(200);
    }

    // Everything the journeys write to the backend log from here on counts.
    const cursor = await backendLogCursor();

    // An individual journey for Bao and a group journey for Minh.
    const individual = await sessions.open(bao);
    const individualId = await scriptedJourney(individual.page, tripDate(2));
    await setStopStart(individual.page, individualId, PLACES.palace, "11:00");
    await saveScheduleFromPlanner(individual.page);

    const group = await sessions.open(minh);
    const groupSessionId = await scriptedJourney(
      group.page,
      tripDate(3),
      "Saigon Weekend",
    );
    // Save is refused while the travel gap stands: a rejected Save is an event.
    const evaluation = await planningApi<{
      inputRevision: number;
      draftRevision: number;
      estimateDigest: string;
    }>(token(minh), "GET", `/planning-sessions/${groupSessionId}/evaluation`);
    const refused = await planningApi(
      token(minh),
      "POST",
      "/schedules",
      {
        sessionId: groupSessionId,
        inputRevision: evaluation.body.inputRevision,
        draftRevision: evaluation.body.draftRevision,
        estimateDigest: evaluation.body.estimateDigest,
      },
      { "Idempotency-Key": `refused-${groupSessionId}` },
    );
    expect(refused.status).toBe(422);
    await setStopStart(group.page, groupSessionId, PLACES.palace, "11:00");
    await saveScheduleFromPlanner(group.page);

    const states = await Promise.all(
      [individualId, groupSessionId].map(getPlanningSessionState),
    );
    expect(states[0]?.events.map((event) => event.kind)).toEqual([
      "planning_started",
      "draft_edited",
      "draft_edited",
      "violations_observed",
      "draft_edited",
      "save_accepted",
    ]);
    expect(states[1]?.events.map((event) => event.kind)).toEqual([
      "planning_started",
      "draft_edited",
      "draft_edited",
      "violations_observed",
      "save_rejected",
      "draft_edited",
      "save_accepted",
    ]);
    const events = states.flatMap((state) => state?.events ?? []);
    const rejected = states[1]?.events.find(
      (event) => event.kind === "save_rejected",
    );
    expect(Object.keys(rejected?.detail ?? {}).length).toBeGreaterThan(0);

    // Event details hold violation codes or the rejection reason only.
    for (const event of events) {
      for (const [key, value] of Object.entries(event.detail)) {
        expect(["codes", "reason"], `${event.kind} detail ${key}`).toContain(
          key,
        );
        for (const word of [value].flat()) {
          expect(word).toMatch(/^[A-Za-z_-]+$/);
        }
      }
    }

    const personal = [linh, minh, an, bao].flatMap((member) => [
      member.displayName,
      member.email,
      encodeURIComponent(member.email),
    ]);
    const confidential = (label: string, text: string) => {
      const lower = text.toLowerCase();
      for (const value of personal) {
        expect(lower, `${label} holds ${value}`).not.toContain(
          value.toLowerCase(),
        );
      }
      for (const cap of caps) {
        expect(holdsNumber(text, cap), `${label} holds the cap ${cap}`).toBe(
          false,
        );
      }
    };
    confidential("planning events", JSON.stringify(events));

    // The backend log retained from the journeys says the same.
    const logs = await readBackendLogsSince(cursor);
    // It covers the journeys: their planning requests are in it.
    expect(logs).toContain("/planning-sessions");
    expect(logs).toContain("/schedules");
    expect(logs).toContain(groupSessionId);
    confidential("backend log", logs);
  });
});
