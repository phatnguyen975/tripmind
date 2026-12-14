import { randomUUID } from "node:crypto";
import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import {
  activateSpendingRelease,
  FREE_PLACES,
  getModelState,
  proposalTurn,
  queueModelTurns,
  resetModel,
  waitForRunState,
  type ModelTurn,
} from "../support/agentHarness.js";
import {
  getOpenMeteoState,
  getPlanningScheduleState,
  getPlanningSessionState,
  restoreHcmR1,
  setOpenMeteoOutage,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  reviewPanel,
  saveScheduleFromPlanner,
  setStopStart,
  startPlanThroughForm,
  stopCard,
  storedStopOrder,
  waitForStoredDraft,
  type JourneyPlace,
} from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  apiAccessToken,
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
} from "../support/travelGroups.js";

const date = tripDate(3);

/** Indoor, so no forecast reaches its checks; closed from 11:30 to 13:30. */
const womensMuseum: JourneyPlace = {
  id: "p005",
  name: "Bảo tàng Phụ nữ Nam Bộ",
  search: "Phụ nữ Nam Bộ",
};
const market: JourneyPlace = {
  id: "p079",
  name: "Chợ Bến Thành",
  search: "Chợ Bến Thành",
};

/** The options of the priced releases at Dinh Độc Lập. */
const ADMISSION = "Vé người lớn";
const ADD_ON = "Thuyết minh tại điểm (giả lập)"; // 15,000 VND
const LARGE_ADD_ON = "Tham quan mở rộng (giả lập)"; // 20,000 VND
const UNRESOLVED_OPTION = "Thuê audio guide";
const FREE_ENTRY = "Vào cửa (miễn phí)";

/** The priced releases make Dinh Độc Lập eligible for Agent Mode too. */
const WITH_PALACE = [...FREE_PLACES, PLACES.palace.id];

interface DraftVisit {
  place: string;
  start: string;
  end: string;
  items: string[];
}

/** A generated schedule that gives each item to every listed traveler. */
function draft(
  day: string,
  visits: DraftVisit[],
  travelers: string[] = ["traveler-1"],
): { output: { stops: unknown[] } } {
  return {
    output: {
      stops: visits.map(({ items, ...visit }) => ({
        date: day,
        ...visit,
        items: items.map((item) => ({ item, qty: 1, for: travelers })),
      })),
    },
  };
}

const postOfficeVisit: DraftVisit = {
  place: "p014",
  start: "09:00",
  end: "09:45",
  items: ["p014-m1"],
};

const palaceVisit = (...items: string[]): DraftVisit => ({
  place: "p013",
  start: "09:00",
  end: "11:00",
  items,
});

/**
 * Takes an open Agent plan through its proposal and generation and returns to
 * the planner with the checked draft.
 */
async function generate(
  page: Page,
  sessionId: string,
  {
    day = date,
    places = FREE_PLACES,
    travelers = ["traveler-1"],
    turns,
    decide,
  }: {
    day?: string;
    places?: readonly string[];
    travelers?: string[];
    turns: ModelTurn[];
    /** Pins and removals on the proposal, before it is confirmed. */
    decide?: () => Promise<void>;
  },
) {
  await queueModelTurns(proposalTurn({ date: day, places, travelers }));
  await page.getByRole("button", { name: "Tìm địa điểm" }).click();
  await waitForRunState(sessionId, "awaiting_confirmation");
  await page.goto(`/plans/${sessionId}/agent`);
  await expect(
    page.getByRole("list", { name: "Địa điểm đề xuất" }).locator(":scope > li"),
  ).toHaveCount(places.length);
  await decide?.();
  await queueModelTurns(...turns);
  await page.getByRole("button", { name: "Xác nhận và tạo lịch" }).click();
  const completed = await waitForRunState(sessionId, "completed");
  await page.goto(`/plans/${sessionId}`);
  return completed;
}

interface Evaluation {
  saveable: boolean;
  totalVnd: number;
  inputRevision: number;
  draftRevision: number;
  estimateDigest: string;
  violations: Array<{ code: string; message: string }>;
  warnings: Array<{ code: string; message: string }>;
  participants: Array<{
    displayName: string;
    estimateVnd: number;
    complete: boolean;
    exceedsApplicableCap: boolean;
  }>;
}

async function evaluate(token: string, sessionId: string) {
  const evaluation = await planningApi<Evaluation>(
    token,
    "GET",
    `/planning-sessions/${sessionId}/evaluation`,
  );
  expect(evaluation.status).toBe(200);
  return evaluation.body;
}

const codes = (notes: Array<{ code: string }>) =>
  notes.map((note) => note.code).sort();

/** Waits until the stored draft evaluates to exactly these violations. */
async function waitForViolations(
  token: string,
  sessionId: string,
  expected: string[],
) {
  await expect
    .poll(async () => codes((await evaluate(token, sessionId)).violations), {
      message: `the draft has ${expected.join(", ") || "no violation"}`,
    })
    .toEqual([...expected].sort());
  return await evaluate(token, sessionId);
}

/**
 * The planner states each reason and disables Save, and a Save sent directly
 * is refused. Nothing is saved.
 */
async function expectSaveRefused(
  page: Page,
  token: string,
  sessionId: string,
  expected: string[],
) {
  const evaluation = await waitForViolations(token, sessionId, expected);
  expect(evaluation.saveable).toBe(false);
  const review = reviewPanel(page);
  for (const { message } of evaluation.violations) {
    expect(message).not.toBe("");
    await expect(review.getByText(message).first()).toBeVisible();
  }
  await expect(
    review.getByRole("button", { name: "Lưu lịch trình" }),
  ).toBeDisabled();
  const refused = await planningApi(
    token,
    "POST",
    "/schedules",
    {
      sessionId,
      inputRevision: evaluation.inputRevision,
      draftRevision: evaluation.draftRevision,
      estimateDigest: evaluation.estimateDigest,
    },
    { "Idempotency-Key": randomUUID() },
  );
  expect(refused.status).toBe(422);
  expect(JSON.stringify(refused.body)).toContain("schedule-invalid");
  for (const code of expected) {
    expect(JSON.stringify(refused.body)).toContain(code);
  }
  expect((await getPlanningSessionState(sessionId))!.scheduleCount).toBe(0);
  return evaluation;
}

/** Opens a stop's options and returns the box of one option for one traveler. */
async function optionBox(
  page: Page,
  place: JourneyPlace,
  option: string,
  person: string,
) {
  const card = stopCard(page, place);
  const summary = card.getByText(/^Lựa chọn \(\d+\)$/);
  await expect(summary).toBeVisible();
  const open = await summary.evaluate(
    (node) => (node.closest("details") as HTMLDetailsElement).open,
  );
  if (!open) await summary.click();
  return card
    .getByRole("group", { name: `Áp dụng cho: ${option}` })
    .getByRole("checkbox", { name: person, exact: true });
}

/** Ticks or clears an option; the box changes once the draft is stored. */
async function choose(
  page: Page,
  place: JourneyPlace,
  option: string,
  person: string,
  checked = true,
) {
  const box = await optionBox(page, place, option, person);
  await box.click();
  await expect(box).toBeChecked({ checked });
}

async function setQuantity(
  page: Page,
  place: JourneyPlace,
  option: string,
  person: string,
  quantity: number,
) {
  const field = stopCard(page, place).getByRole("spinbutton", {
    name: `Số lượng cho ${person}: ${option}`,
  });
  await field.fill(String(quantity));
  await field.press("Enter");
}

/** Confirms Save from the review panel and returns the server's answer. */
async function submitSave(page: Page) {
  const answer = page.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      response.url().endsWith("/schedules"),
  );
  await reviewPanel(page)
    .getByRole("button", { name: "Lưu lịch trình" })
    .click();
  await page
    .getByRole("dialog", { name: "Xem lại và lưu lịch trình" })
    .getByRole("button", { name: "Lưu lịch trình" })
    .click();
  const response = await answer;
  return { status: response.status(), body: await response.text() };
}

/** The first published public holiday beyond the forecast horizon. */
function nextHoliday(): string {
  const after = tripDate(7);
  const dates = [2026, 2027].flatMap((year) => {
    const file = new URL(
      `../../../../../../data/vn-public-holidays/${year}/holidays-VN-${year}-r1.json`,
      import.meta.url,
    );
    const calendar = JSON.parse(readFileSync(file, "utf8")) as {
      holidays: Array<{ date: string }>;
    };
    return calendar.holidays.map((holiday) => holiday.date);
  });
  const next = dates.sort().find((day) => day > after);
  if (!next) throw new Error(`no published holiday after ${after}`);
  return next;
}

/** Linh opens an Agent plan for herself. */
async function openPlan(sessions: MemberSessions, day = date) {
  const linh = await seedAccount("Linh");
  const { page } = await sessions.open(linh);
  const token = await apiAccessToken(linh);
  const sessionId = await startPlanThroughForm(page, {
    agent: true,
    date: day,
  });
  return { linh, page, token, sessionId };
}

test.describe("Spending and Save rules on edited Agent drafts (FEAT-006-T12.7)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await setOpenMeteoOutage(false);
    await restoreHcmR1();
    await sessions.closeAll();
  });

  test("T12.7-AC-01: the estimate comes from the checked selections, not from a total the model supplies", async () => {
    await activateSpendingRelease("checked");
    const { page, token, sessionId } = await openPlan(sessions);
    const turn = draft(date, [palaceVisit("p013-m1")]);
    const state = await generate(page, sessionId, {
      places: WITH_PALACE,
      // The first answer claims a total, which no output has a field for.
      turns: [{ output: { ...turn.output, totalVnd: 1 } }, turn],
    });
    expect(state.runs[0]!.repairRounds).toBe(1);
    expect(JSON.stringify(state.session.draft)).not.toContain("totalVnd");
    expect((await evaluate(token, sessionId)).totalVnd).toBe(70_000);

    await choose(page, PLACES.palace, ADD_ON, "Linh");
    await setQuantity(page, PLACES.palace, ADD_ON, "Linh", 2);
    await expect
      .poll(async () => (await evaluate(token, sessionId)).totalVnd)
      .toBe(100_000);
    await expect(reviewPanel(page)).toContainText(/100\.000\s₫/);
  });

  test("T12.7-AC-02: a stop without a checked explicit selection is not saved, and a free-entry one costs nothing", async () => {
    test.slow();
    await activateSpendingRelease("checked");
    const { page, token, sessionId } = await openPlan(sessions);
    await generate(page, sessionId, {
      places: WITH_PALACE,
      turns: [draft(date, [postOfficeVisit])],
    });

    await test.step("one checked zero-priced selection is a complete 0 VND stop", async () => {
      const free = await waitForViolations(token, sessionId, []);
      expect(free.saveable).toBe(true);
      expect(free.participants).toEqual([
        expect.objectContaining({ estimateVnd: 0, complete: true }),
      ]);
    });

    await test.step("a listed free price alone is incomplete spending", async () => {
      await choose(page, PLACES.postOffice, FREE_ENTRY, "Linh", false);
      const refused = await expectSaveRefused(page, token, sessionId, [
        "agentSelectionRequired",
      ]);
      expect(refused.participants[0]!.complete).toBe(false);
      await choose(page, PLACES.postOffice, FREE_ENTRY, "Linh");
    });

    await test.step("a listed admission price alone is missing admission", async () => {
      await addStopThroughPicker(page, sessionId, PLACES.palace);
      await setStopStart(page, sessionId, PLACES.palace, "11:00");
      const listed = await expectSaveRefused(page, token, sessionId, [
        "agentSelectionRequired",
        "agentAdmissionRequired",
      ]);
      expect(listed.totalVnd).toBe(0);
      expect(listed.participants[0]!.complete).toBe(false);

      await choose(page, PLACES.palace, ADD_ON, "Linh");
      await expectSaveRefused(page, token, sessionId, [
        "agentAdmissionRequired",
      ]);
    });

    await test.step("an option whose charge is unresolved is unresolved spending", async () => {
      await expect(
        await optionBox(page, PLACES.palace, UNRESOLVED_OPTION, "Linh"),
      ).toBeDisabled();
      await choose(page, PLACES.palace, ADMISSION, "Linh");
      await waitForViolations(token, sessionId, []);

      // The selected add-on's charge becomes unresolved.
      await activateSpendingRelease("unresolvedAddOn");
      await page.reload();
      await expectSaveRefused(page, token, sessionId, ["optionUnresolved"]);
    });
  });

  test("T12.7-AC-03: the lowest cap of a selected traveler applies to each of them, and no cap is shown", async () => {
    await activateSpendingRelease("checked");
    const [linh, minh, an] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
    ]);
    const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
      minh,
      an,
    ]);
    const token = tokens.get(linh.accountId)!;
    const budget = await groupsApi(token, "PATCH", `/groups/${groupId}`, {
      groupBudgetVnd: 300_000,
    });
    expect(budget.status).toBe(200);
    for (const [member, cap] of [
      [minh, 100_000],
      [an, 50_000],
    ] as const) {
      const set = await groupsApi(
        tokens.get(member.accountId)!,
        "PUT",
        `/groups/${groupId}/my-cap`,
        { personalCapVnd: cap },
      );
      expect(set.status).toBe(200);
    }

    const { page } = await sessions.open(linh);
    const sessionId = await startPlanThroughForm(page, {
      agent: true,
      groupName: "Saigon Weekend",
      date,
    });
    const outsider = page.getByRole("checkbox", { name: /An/ });
    await outsider.click();
    await expect(outsider).not.toBeChecked();
    await page.getByRole("button", { name: "Cập nhật người tham gia" }).click();
    await expect
      .poll(async () =>
        [
          ...((await getPlanningSessionState(sessionId))!.session.request
            .participantIds as string[]),
        ].sort(),
      )
      .toEqual([linh.accountId, minh.accountId].sort());

    const travelers = ["traveler-1", "traveler-2"];
    await generate(page, sessionId, {
      places: WITH_PALACE,
      travelers,
      turns: [draft(date, [palaceVisit("p013-m1")], travelers)],
    });

    // 90,000 VND each: within Minh's 100,000 and over An's 50,000, which
    // does not count.
    for (const person of ["Linh", "Minh"]) {
      await choose(page, PLACES.palace, LARGE_ADD_ON, person);
    }
    await expect
      .poll(async () =>
        (await evaluate(token, sessionId)).participants.map(
          (person) => person.estimateVnd,
        ),
      )
      .toEqual([90_000, 90_000]);
    expect((await waitForViolations(token, sessionId, [])).saveable).toBe(true);

    // Linh, who set no cap, goes to 110,000 VND.
    await setQuantity(page, PLACES.palace, LARGE_ADD_ON, "Linh", 2);
    const over = await expectSaveRefused(page, token, sessionId, [
      "participantCapExceeded",
    ]);
    expect(
      Object.fromEntries(
        over.participants.map((person) => [
          person.displayName,
          [person.estimateVnd, person.exceedsApplicableCap],
        ]),
      ),
    ).toEqual({ Linh: [110_000, true], Minh: [90_000, false] });
    expect(over.totalVnd).toBe(200_000);
    expect(over.violations[0]!.message).not.toContain("Minh");
    expect(JSON.stringify(over)).not.toMatch(
      /(?<![0-9])(100000|50000)(?![0-9])/,
    );
    expect(await page.locator("body").innerText()).not.toMatch(
      /(?<![0-9.])(100\.000|50\.000)(?![0-9.])/,
    );
  });

  test("T12.7-AC-04: Save refuses a stop across a break and a travel gap that is too short", async () => {
    const { page, token, sessionId } = await openPlan(sessions);
    await generate(page, sessionId, {
      turns: [draft(date, [postOfficeVisit])],
    });
    await addStopThroughPicker(page, sessionId, womensMuseum);
    await setStopStart(page, sessionId, womensMuseum, "10:15");
    await choose(page, womensMuseum, "Vé vào cửa (miễn phí)", "Linh");
    expect((await waitForViolations(token, sessionId, [])).saveable).toBe(true);

    // The post office visit ends at 09:45, so there is no time to travel.
    await setStopStart(page, sessionId, womensMuseum, "09:45");
    await expectSaveRefused(page, token, sessionId, ["travelGap"]);

    // The museum is closed from 11:30 to 13:30.
    await setStopStart(page, sessionId, womensMuseum, "11:00");
    await expectSaveRefused(page, token, sessionId, ["openingPeriod"]);
  });

  test("T12.7-AC-04: a holiday closure is refused at Save, and unverified holiday hours are a saved warning", async () => {
    const holiday = nextHoliday();
    await activateSpendingRelease("checked");
    const { page, token, sessionId } = await openPlan(sessions, holiday);
    await generate(page, sessionId, {
      day: holiday,
      places: WITH_PALACE,
      turns: [draft(holiday, [palaceVisit("p013-m1")])],
    });
    const reviewed = await waitForViolations(token, sessionId, []);
    expect(codes(reviewed.warnings)).toContain("holidayHoursUnverified");
    await expect(
      reviewPanel(page).getByRole("button", { name: "Lưu lịch trình" }),
    ).toBeEnabled();

    // The reviewed draft is submitted against a release that closes the place.
    await activateSpendingRelease("holidayClosed", holiday);
    const answer = await submitSave(page);
    expect(answer.status).toBe(422);
    expect(answer.body).toContain("holidayClosure");
    await page.reload();
    await expectSaveRefused(page, token, sessionId, ["holidayClosure"]);

    await activateSpendingRelease("checked");
    await page.reload();
    const scheduleId = await saveScheduleFromPlanner(page);
    const saved = (await getPlanningScheduleState(scheduleId))!;
    expect(saved.schedules[0]!.revisions[0]!.warnings).toContainEqual(
      expect.objectContaining({ code: "holidayHoursUnverified" }),
    );
  });

  test("T12.7-AC-04: missing forecast hours under an outage are a saved warning", async () => {
    const { page, token, sessionId } = await openPlan(sessions);
    await generate(page, sessionId, {
      turns: [draft(date, [postOfficeVisit])],
    });
    // The outage reaches only a forecast cell the backend has not fetched.
    const { cachedCells } = await getOpenMeteoState();
    const outdoor = [
      { place: PLACES.starlightBridge, cell: "10.7,106.7", item: FREE_ENTRY },
      { place: PLACES.buuLong, cell: "10.9,106.8", item: "Vào cửa" },
    ].find((candidate) => !cachedCells.includes(candidate.cell));
    if (!outdoor) throw new Error("Both outage cells are cached in this run.");

    await setOpenMeteoOutage(true);
    await addStopThroughPicker(page, sessionId, outdoor.place);
    await setStopStart(page, sessionId, outdoor.place, "12:00");
    await choose(page, outdoor.place, outdoor.item, "Linh");
    const evaluation = await waitForViolations(token, sessionId, []);
    expect(codes(evaluation.warnings)).toEqual(["forecastUnavailable"]);

    const scheduleId = await saveScheduleFromPlanner(page);
    const saved = (await getPlanningScheduleState(scheduleId))!;
    expect(saved.schedules[0]!.revisions[0]!.warnings).toContainEqual(
      expect.objectContaining({ code: "forecastUnavailable" }),
    );
  });

  test("T12.7-AC-04: a changed price is shown for review, and a retired option is refused", async () => {
    await activateSpendingRelease("checked");
    const { page, token, sessionId } = await openPlan(sessions);
    await generate(page, sessionId, {
      places: WITH_PALACE,
      turns: [draft(date, [palaceVisit("p013-m1", "p013-m2")])],
    });
    expect((await waitForViolations(token, sessionId, [])).totalVnd).toBe(
      85_000,
    );
    await expect(reviewPanel(page)).toContainText(/85\.000\s₫/);

    await activateSpendingRelease("repriced");
    expect((await submitSave(page)).status).toBe(409);
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText("Chi phí dự kiến đã thay đổi");
    await expect(dialog).toContainText(/90\.000\s₫/);
    await expect(
      dialog.getByRole("button", { name: "Lưu với chi phí mới" }),
    ).toBeVisible();
    expect((await getPlanningSessionState(sessionId))!.scheduleCount).toBe(0);

    // The reviewed draft is submitted against a release without the add-on.
    await page.reload();
    await expect(reviewPanel(page)).toContainText(/90\.000\s₫/);
    await activateSpendingRelease("retiredAddOn");
    const answer = await submitSave(page);
    expect(answer.status).toBe(422);
    expect(answer.body).toContain("optionNotInRelease");
    await page.reload();
    await expectSaveRefused(page, token, sessionId, ["optionNotInRelease"]);
  });

  test("T12.7-AC-05: Linh swaps the pinned museum for the removed market and saves without confirming again", async () => {
    const { page, token, sessionId } = await openPlan(sessions);
    const generated = await generate(page, sessionId, {
      places: [...FREE_PLACES.slice(0, 9), market.id],
      turns: [
        draft(date, [
          { place: "p005", start: "09:00", end: "10:00", items: ["p005-m1"] },
        ]),
      ],
      decide: async () => {
        await page
          .getByRole("button", { name: `Ghim ${womensMuseum.name}` })
          .click();
        await expect(page.getByText("Đã ghim (1)")).toBeVisible();
        await page.getByRole("button", { name: `Loại ${market.name}` }).click();
        await expect(page.getByText("Đã loại (1)")).toBeVisible();
      },
    });
    const asked = (await getModelState()).requests.length;

    await stopCard(page, womensMuseum)
      .getByRole("button", { name: "Đổi địa điểm" })
      .click();
    const picker = page.getByRole("dialog");
    await picker
      .getByRole("searchbox", { name: "Tìm địa điểm" })
      .fill(market.search);
    await picker.getByRole("button", { name: new RegExp(market.name) }).click();
    await waitForStoredDraft(
      sessionId,
      "the market replaced the museum",
      (state) => storedStopOrder(state).join() === market.id,
    );
    await choose(page, market, "Vào chợ", "Linh");
    expect((await waitForViolations(token, sessionId, [])).saveable).toBe(true);

    const scheduleId = await saveScheduleFromPlanner(page);
    const saved = (await getPlanningScheduleState(scheduleId))!;
    expect(saved.runs).toEqual(generated.runs);
    expect((await getModelState()).requests).toHaveLength(asked);
    expect(saved.schedules[0]!.revisions[0]).toMatchObject({
      originatingRunId: generated.runs[0]!.runId,
      stops: [expect.objectContaining({ placeId: market.id })],
    });
  });
});
