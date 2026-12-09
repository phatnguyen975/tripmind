import { expect, test, type Page } from "@playwright/test";
import {
  getJourneyEnv,
  getPlanningScheduleState,
  type SavedScheduleRevisionRow,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  saveScheduleFromPlanner,
  setStopStart,
  startPlanThroughForm,
} from "../support/plannerPage.js";
import { tripDate } from "../support/planning.js";
import {
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
  type SyntheticAccount,
} from "../support/travelGroups.js";

/** Sets the group budget through the Group page, as the organizer does. */
async function setGroupBudget(page: Page, groupId: string, amount: number) {
  await page.goto(`/groups/${groupId}`);
  await page.getByRole("button", { name: "Đổi ngân sách" }).click();
  const dialog = page.getByRole("dialog");
  await dialog
    .getByRole("textbox", { name: "Số tiền (₫)" })
    .fill(String(amount));
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog).toBeHidden();
}

interface Captured {
  url: string;
  status: number;
  text: string;
}

/**
 * Collects every planning response (sessions, evaluations, schedules) a page
 * receives, success or problem. Call the returned function to wait until each
 * body has been read.
 */
function capturePlanning(page: Page): () => Promise<Captured[]> {
  const { apiUrl } = getJourneyEnv();
  const pending: Promise<Captured>[] = [];
  page.on("response", (response) => {
    const path = response.url().slice(apiUrl.length);
    if (!response.url().startsWith(apiUrl)) return;
    if (!/^\/(planning-sessions|schedules)(\/|\?|$)/.test(path)) return;
    pending.push(
      response
        .text()
        .then((text) => ({ url: path, status: response.status(), text })),
    );
  });
  return () => Promise.all(pending);
}

/** Every key, at any depth, of the JSON bodies, with its value. */
function keyedValues(bodies: Captured[]): Array<[string, unknown]> {
  const found: Array<[string, unknown]> = [];
  const visit = (node: unknown) => {
    if (node && typeof node === "object") {
      for (const [key, value] of Object.entries(node)) {
        found.push([key, value]);
        visit(value);
      }
    }
  };
  for (const body of bodies) {
    try {
      visit(JSON.parse(body.text));
    } catch {
      // A body that is not JSON holds no keys to list.
    }
  }
  return found;
}

/** Whether the text holds the whole number, not part of a longer one. */
function holdsNumber(text: string, value: number): boolean {
  return new RegExp(`(?<![0-9])${value}(?![0-9])`).test(text);
}

interface SavedGroupSchedule {
  linh: SyntheticAccount;
  minh: SyntheticAccount;
  an: SyntheticAccount;
  groupId: string;
  tokens: Map<string, string>;
  scheduleId: string;
  revision: SavedScheduleRevisionRow;
  /** Minh's session, which planned and saved the schedule. */
  minhPage: Page;
  /** An's own session. */
  anPage: Page;
  /** Linh's own session, the organizer's. */
  linhPage: Page;
  /** Every planning response each member's session received so far. */
  captured: Array<() => Promise<Captured[]>>;
}

/** Caps that members set before any plan exists; each is a distinct number. */
const MINH_CAP_VND = 900_017;
const AN_CAP_VND = 700_031;

/**
 * Prepares the group (budget 3,000,000 VND, personal caps above any estimate),
 * has Minh plan and save one costly stop in the browser, and opens each
 * member's own session. Planning responses are captured from the start.
 */
async function saveGroupSchedule(
  sessions: MemberSessions,
): Promise<SavedGroupSchedule> {
  const [linh, minh, an] = await Promise.all([
    seedAccount("Linh"),
    seedAccount("Minh"),
    seedAccount("An"),
  ]);
  const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
    minh,
    an,
  ]);
  const token = (member: SyntheticAccount) =>
    tokens.get(member.accountId) ?? "";
  const budget = await groupsApi(token(linh), "PATCH", `/groups/${groupId}`, {
    groupBudgetVnd: 3_000_000,
  });
  expect(budget.status).toBe(200);
  for (const [member, cap] of [
    [minh, MINH_CAP_VND],
    [an, AN_CAP_VND],
  ] as const) {
    const set = await groupsApi(
      token(member),
      "PUT",
      `/groups/${groupId}/my-cap`,
      { personalCapVnd: cap },
    );
    expect(set.status).toBe(200);
  }

  const planner = await sessions.open(minh);
  const captured = [capturePlanning(planner.page)];
  const sessionId = await startPlanThroughForm(planner.page, {
    groupName: "Saigon Weekend",
    date: tripDate(2),
  });
  await addStopThroughPicker(planner.page, sessionId, PLACES.palace);
  await setStopStart(planner.page, sessionId, PLACES.palace, "09:00");
  const scheduleId = await saveScheduleFromPlanner(planner.page);

  const anSession = await sessions.open(an);
  captured.push(capturePlanning(anSession.page));
  const linhSession = await sessions.open(linh);
  captured.push(capturePlanning(linhSession.page));

  const state = await getPlanningScheduleState(scheduleId);
  const revision = state?.schedules[0]?.revisions[0];
  expect(revision?.participants).toHaveLength(3);
  expect(revision?.participants.every((p) => p.estimatedSpendVnd > 0)).toBe(
    true,
  );
  return {
    linh,
    minh,
    an,
    groupId,
    tokens,
    scheduleId,
    revision: revision as SavedScheduleRevisionRow,
    minhPage: planner.page,
    anPage: anSession.page,
    linhPage: linhSession.page,
    captured,
  };
}

test.describe("Over-budget status after a group budget change (FEAT-004-T11.4)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T11.4-AC-01: members see the saved group schedule over budget after Linh lowers the budget, and within limits after she raises it", async () => {
    const saved = await saveGroupSchedule(sessions);
    const viewers = [saved.minhPage, saved.anPage];
    for (const page of viewers) {
      await page.goto(`/schedules/${saved.scheduleId}`);
      await expect(
        page.getByRole("region", { name: "Trong giới hạn" }),
      ).toBeVisible();
    }
    const spending = (page: Page) =>
      page.getByRole("region", { name: "Chi phí dự kiến" }).innerText();
    const spendingAtSave = await spending(saved.minhPage);

    // Linh lowers the budget below the accepted total.
    await setGroupBudget(saved.linhPage, saved.groupId, 100_000);
    for (const page of viewers) {
      await page.reload();
      const status = page.getByRole("region", { name: "Vượt ngân sách" });
      await expect(status).toBeVisible();
      await expect(status).toContainText("Tổng chi phí vượt ngân sách nhóm");
      await expect(
        page.getByRole("region", { name: "Trong giới hạn" }),
      ).toHaveCount(0);
      expect(await spending(page)).toBe(spendingAtSave);
    }
    const lowered = await getPlanningScheduleState(saved.scheduleId);
    expect(lowered?.schedules[0]?.currentRevisionNo).toBe(1);
    expect(lowered?.schedules[0]?.revisions[0]?.participants).toEqual(
      saved.revision.participants,
    );

    // Raised again, the members see it within limits.
    await setGroupBudget(saved.linhPage, saved.groupId, 5_000_000);
    for (const page of viewers) {
      await page.reload();
      await expect(
        page.getByRole("region", { name: "Trong giới hạn" }),
      ).toBeVisible();
      await expect(
        page.getByRole("region", { name: "Vượt ngân sách" }),
      ).toHaveCount(0);
      expect(await spending(page)).toBe(spendingAtSave);
    }
  });

  test("T11.4-AC-02: no planning response carries a cap value, an excess amount or the member who set a cap", async () => {
    const saved = await saveGroupSchedule(sessions);
    const lowestCap = 30_011;
    const caps = [MINH_CAP_VND, AN_CAP_VND, lowestCap];

    // An lowers the cap under every accepted estimate: the members see the
    // schedule over budget although the group budget is untouched.
    const lowered = await groupsApi(
      saved.tokens.get(saved.an.accountId) ?? "",
      "PUT",
      `/groups/${saved.groupId}/my-cap`,
      { personalCapVnd: lowestCap },
    );
    expect(lowered.status).toBe(200);
    const pages = [saved.minhPage, saved.anPage, saved.linhPage];
    for (const page of pages) {
      await page.goto(`/schedules/${saved.scheduleId}`);
      const status = page.getByRole("region", { name: "Vượt ngân sách" });
      await expect(status).toBeVisible();
      await expect(status).toContainText("vượt mức chi tiêu cá nhân áp dụng");
      await expect(status).not.toContainText(
        "Tổng chi phí vượt ngân sách nhóm",
      );
      // The page shows no cap value either, in any format.
      const shown = await page.locator("body").innerText();
      for (const cap of caps) {
        expect(shown).not.toContain(cap.toLocaleString("vi-VN"));
        expect(shown).not.toContain(String(cap));
      }
    }
    await saved.linhPage.goto("/plans?tab=saved");
    await expect(
      saved.linhPage
        .getByRole("list", { name: "Đã lưu" })
        .getByText("Vượt ngân sách"),
    ).toBeVisible();

    // Every planning response of the journey, from all three sessions.
    const bodies = (await Promise.all(saved.captured.map((c) => c()))).flat();
    const urls = bodies.map((body) => body.url);
    // The planner reads its evaluation inside the session response.
    expect(urls.some((url) => url.startsWith("/planning-sessions/"))).toBe(
      true,
    );
    expect(
      bodies.some((body) => body.text.includes("exceedsApplicableCap")),
    ).toBe(true);
    expect(urls).toContain("/schedules");
    expect(urls).toContain(`/schedules/${saved.scheduleId}`);
    expect(urls.some((url) => url.startsWith("/schedules?"))).toBe(true);
    const text = bodies.map((body) => body.text).join("\n");
    expect(text).toContain("applicableCap");

    // No cap value, as a number in any body.
    for (const cap of caps) {
      expect(holdsNumber(text, cap), `a body holds the cap ${cap}`).toBe(false);
    }

    // No amount over a cap: each estimate and the total less each cap.
    const estimates = saved.revision.participants.map(
      (person) => person.estimatedSpendVnd,
    );
    const total = estimates.reduce((sum, vnd) => sum + vnd, 0);
    for (const cap of caps) {
      for (const amount of [...estimates, total]) {
        if (amount > cap) {
          expect(
            holdsNumber(text, amount - cap),
            `a body holds ${amount} less the cap ${cap}`,
          ).toBe(false);
        }
      }
    }

    // The only cap-related fields are flags and lists of participants.
    const allowed = new Set(["participantsOverCap", "exceedsApplicableCap"]);
    const capFields = keyedValues(bodies).filter(([key]) => /cap/i.test(key));
    expect(capFields.length).toBeGreaterThan(0);
    for (const [key, value] of capFields) {
      expect(allowed.has(key), `field ${key} is not allowed`).toBe(true);
      expect(
        typeof value === "boolean" ||
          (Array.isArray(value) && value.every((v) => typeof v === "string")),
        `field ${key} holds a cap detail`,
      ).toBe(true);
    }

    // The member who set the lowest cap is not singled out: every
    // participant whose estimate exceeds it is listed alike.
    const participantIds = saved.revision.participants
      .map((person) => person.accountId)
      .sort();
    const overCapLists = keyedValues(bodies)
      .filter(
        ([key, value]) =>
          key === "participantsOverCap" && (value as string[]).length > 0,
      )
      .map(([, value]) => [...(value as string[])].sort());
    expect(overCapLists.length).toBeGreaterThan(0);
    for (const list of overCapLists) {
      expect(list).toEqual(participantIds);
    }
  });
});
