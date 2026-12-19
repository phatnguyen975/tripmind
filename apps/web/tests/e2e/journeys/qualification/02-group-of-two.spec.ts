import { randomUUID } from "node:crypto";
import { expect, test, type Page } from "@playwright/test";
import {
  FREE_PLACES,
  getModelState,
  proposalTurn,
  type ModelTurn,
} from "../support/agentHarness.js";
import {
  getOpenMeteoState,
  getPlanningScheduleState,
  getPlanningSessionState,
  setOpenMeteoOutage,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  reviewPanel,
  setStopStart,
  startPlanThroughForm,
  stopCard,
  type JourneyPlace,
} from "../support/plannerPage.js";
import {
  OUTDOOR_PLACES_BY_CELL,
  planningApi,
  tripDate,
} from "../support/planning.js";
import {
  activatePricedRelease,
  adoptResult,
  allowStages,
  attachEvidence,
  attachProposal,
  expectCheckedEnd,
  expectCheckedProposal,
  expectMeteredCallsMatchRun,
  expectProposalShown,
  isRealModel,
  markEvidence,
  readProposal,
  readSessionDraft,
  resetProvider,
  restoreRelease,
  resultPlaceIds,
  retireSelectedOption,
  runEvidenceSince,
  saveBody,
  scripted,
  seedGroup,
  shownVnd,
  sumOfSelections,
  waitForRunToEnd,
  waitForRunToSettle,
  type Proposal,
} from "../support/qualification.js";
import { MemberSessions } from "../support/travelGroups.js";

const date = tripDate(3);

const OUTDOOR_ADMISSION: Record<
  string,
  { name: string; search: string; option: string; free: boolean }
> = {
  p023: {
    name: "Khu di tích Địa đạo Củ Chi - Bến Đình",
    search: "Địa đạo Củ Chi",
    option: "Vé vào cổng người lớn (khách Việt Nam)",
    free: false,
  },
  p055: {
    name: "Khu du lịch sinh thái Vàm Sát",
    search: "Vàm Sát",
    option: "Vé vào cổng (đường bộ, gồm xe điện)",
    free: false,
  },
  p035: { ...PLACES.buuLong, option: "Vào cửa", free: true },
  p050: {
    name: "Công viên Grand Park",
    search: "Grand Park",
    option: "Vé Hòn Đảo Nhiệt Đới – người lớn, T2–T6",
    free: false,
  },
  p047: {
    name: "Công viên Văn hóa Đầm Sen",
    search: "Đầm Sen",
    option: "Vé tham quan trong ngày (cao trên 1m4, mua tại cổng chính)",
    free: false,
  },
  p024: { ...PLACES.starlightBridge, option: "Vào cửa (miễn phí)", free: true },
};
const travelers = ["traveler-1", "traveler-2"];

/** The scripted proposal adds Dinh Độc Lập, which the priced release prices. */
const SCRIPTED_PLACES = [...FREE_PLACES, PLACES.palace.id];

/** The scripted draft: Dinh Độc Lập with its admission and add-on for both. */
const scriptedDraft: ModelTurn = {
  output: {
    stops: [
      {
        date,
        place: PLACES.palace.id,
        start: "09:00",
        end: "11:00",
        items: ["p013-m1", "p013-m2"].map((item) => ({
          item,
          qty: 1,
          for: travelers,
        })),
      },
    ],
  },
};

/**
 * Outdoor places, one in each forecast cell other than the main one, with
 * their admission option. hcm-r9 checks every one of these options; the
 * scripted hcm-r1 checks only the free ones, so the scripted journey has two
 * places to choose from.
 */
const OUTDOOR = OUTDOOR_PLACES_BY_CELL.map(({ placeId, cell }) => ({
  cell,
  place: { id: placeId, ...OUTDOOR_ADMISSION[placeId]! },
})).filter(({ place }) => isRealModel || place.free);

interface Evaluation {
  saveable: boolean;
  totalVnd: number;
  inputRevision: number;
  draftRevision: number;
  estimateDigest: string;
  violations: Array<{ code: string }>;
  warnings: Array<{ code: string }>;
}

async function evaluate(token: string, sessionId: string) {
  const read = await planningApi<Evaluation>(
    token,
    "GET",
    `/planning-sessions/${sessionId}/evaluation`,
  );
  expect(read.status).toBe(200);
  return read.body;
}

const codes = (notes: Array<{ code: string }>) =>
  notes.map((note) => note.code).sort();

/**
 * The place to pin and the place to remove. The scripted journey pins Dinh Độc
 * Lập, whose add-on a later release retires.
 */
function decide(proposal: Proposal) {
  const places = proposal.candidates.map((candidate) => candidate.place);
  const pin = isRealModel
    ? places[0]!
    : places.find((place) => place.placeId === PLACES.palace.id)!;
  const removal = [...places]
    .reverse()
    .find((place) => place.placeId !== pin.placeId)!;
  return { pin, removal, ids: places.map((place) => place.placeId) };
}

const asJourneyPlace = (place: { placeId: string; nameVi: string }) => ({
  id: place.placeId,
  name: place.nameVi,
  search: place.nameVi,
});

/**
 * Ticks the first enabled option a person has not chosen at any stop, or clears the
 * one ticked before. Returns a function that clicks the same box again.
 */
async function toggleFirstOpenOption(
  page: Page,
  places: JourneyPlace[],
  person: string,
): Promise<() => Promise<void>> {
  for (const place of places) {
    const card = stopCard(page, place);
    const summary = card.getByText(/^Lựa chọn \(\d+\)$/);
    await expect(summary).toBeVisible();
    const open = await summary.evaluate(
      (node) => (node.closest("details") as HTMLDetailsElement).open,
    );
    if (!open) await summary.click();
    const boxes = card
      .getByRole("group", { name: /^Áp dụng cho: / })
      .getByRole("checkbox", { name: person, exact: true });
    await expect(boxes.first()).toBeVisible();
    for (const box of await boxes.all()) {
      // The planner disables an option the person cannot take at this stop.
      if ((await box.isChecked()) || !(await box.isEnabled())) continue;
      const click = async (checked: boolean) => {
        // The box changes once the draft is stored, so `check` can't be used.
        await box.click();
        await expect(box).toBeChecked({ checked });
      };
      await click(true);
      return () => click(false);
    }
  }
  throw new Error(`${person} has chosen every option of every stop`);
}

/** The estimate is the backend's sum of the checked selections, as shown. */
async function expectEstimateOfSelections(
  page: Page,
  token: string,
  sessionId: string,
) {
  let sum = 0;
  await expect
    .poll(
      async () => {
        const evaluation = await evaluate(token, sessionId);
        const draft = await readSessionDraft(token, sessionId);
        sum = sumOfSelections(draft);
        return (
          evaluation.draftRevision === draft.draftRevision &&
          evaluation.totalVnd === sum
        );
      },
      { message: "the estimate is the sum of the checked selections" },
    )
    .toBe(true);
  await expect(reviewPanel(page)).toContainText(shownVnd(sum));
  return sum;
}

/** How far a forecast cell lies from the centre of Ho Chi Minh City. */
function fromCentre(cell: string): number {
  const [lat, lon] = cell.split(",").map(Number);
  return (lat! - 10.78) ** 2 + (lon! - 106.7) ** 2;
}

/** Adds an outdoor stop and finds a start that breaks no planning rule. */
async function addOutdoorStop(
  page: Page,
  token: string,
  sessionId: string,
  people: string[],
) {
  const draft = await readSessionDraft(token, sessionId);
  const stops = draft.itinerary.flatMap((day) => day.stops);
  const inDraft = stops.map((stop) => stop.place.placeId);
  const { cachedCells } = await getOpenMeteoState();
  // A real-model draft can fill the afternoon, so the place nearest the city
  // centre is tried first: a distant one, such as Củ Chi, leaves no start
  // after the last stop before it closes.
  const outdoor = OUTDOOR.filter(
    ({ place, cell }) =>
      !cachedCells.includes(cell) && !inDraft.includes(place.id),
  ).sort((a, b) => fromCentre(a.cell) - fromCentre(b.cell))[0];
  if (!outdoor)
    throw new Error("No outdoor place in an uncached forecast cell.");

  await setOpenMeteoOutage(true);
  await addStopThroughPicker(page, sessionId, outdoor.place);
  for (const person of people) {
    const card = stopCard(page, outdoor.place);
    const summary = card.getByText(/^Lựa chọn \(\d+\)$/);
    const open = await summary.evaluate(
      (node) => (node.closest("details") as HTMLDetailsElement).open,
    );
    if (!open) await summary.click();
    const box = card
      .getByRole("group", { name: `Áp dụng cho: ${outdoor.place.option}` })
      .getByRole("checkbox", { name: person, exact: true });
    await box.click();
    await expect(box).toBeChecked();
  }
  // A start after the last stop comes first. A real-model draft can run
  // into the evening, so a gap earlier in the day is tried next.
  const lastEnd = Math.max(480, ...stops.map((stop) => stop.endMinute));
  const after = Math.ceil((lastEnd + 60) / 30) * 30;
  const starts = Array.from(
    { length: (1200 - 480) / 30 + 1 },
    (_, i) => 480 + i * 30,
  );
  const tried = [
    ...starts.filter((start) => start >= after),
    ...starts.filter((start) => start < after),
  ];
  let last: string[] = [];
  for (const start of tried) {
    const time = `${String(Math.floor(start / 60)).padStart(2, "0")}:${String(start % 60).padStart(2, "0")}`;
    await setStopStart(page, sessionId, outdoor.place, time);
    const evaluation = await evaluate(token, sessionId);
    if (evaluation.violations.length === 0) return evaluation;
    last = codes(evaluation.violations);
  }
  throw new Error(
    `No start suits ${outdoor.place.id}; the last one broke ${last.join(", ")}.`,
  );
}

/** Confirms Save in the browser and returns the server's answer. */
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

test.describe("Qualification: a group of two from proposal to Save (FEAT-006-T13.2)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetProvider();
    await restoreRelease();
  });

  test.afterEach(async () => {
    await setOpenMeteoOutage(false);
    await restoreRelease();
    await resetProvider();
    await sessions.closeAll();
  });

  test("T13.2-AC-01, AC-03, AC-06 & AC-07: Linh plans with the model for two, edits, is checked at Save and shares one schedule", async () => {
    allowStages(2);
    await activatePricedRelease();
    const { groupName, members, tokens } = await seedGroup(2);
    const [linh, minh] = members as [
      (typeof members)[number],
      (typeof members)[number],
    ];
    const token = tokens.get(linh.accountId)!;
    const minhToken = tokens.get(minh.accountId)!;
    const { page } = await sessions.open(linh);
    const sessionId = await startPlanThroughForm(page, {
      agent: true,
      groupName,
      date,
    });
    const mark = await markEvidence();

    let proposal: Proposal;
    let runId = "";
    await test.step("AC-01: the proposal scores both participants", async () => {
      await scripted(
        proposalTurn({ date, travelers, places: SCRIPTED_PLACES }),
      );
      await page
        .getByRole("button", { name: "Tìm địa điểm", exact: true })
        .click();
      const { run } = await waitForRunToSettle(sessionId);
      expect(run.state).toBe("awaiting_confirmation");
      runId = run.runId;
      proposal = await readProposal(token, sessionId, runId);
      await attachProposal(proposal);
      await expectCheckedProposal(
        proposal,
        [linh.accountId, minh.accountId],
        [date],
      );
      await expectProposalShown(page, sessionId, proposal.candidates.length);
    });

    let pinId = "";
    let removalId = "";
    let candidateIds: string[] = [];
    await test.step("AC-03: two concurrent confirmations identify one generation", async () => {
      const { pin, removal, ids } = decide(proposal);
      [pinId, removalId, candidateIds] = [pin.placeId, removal.placeId, ids];
      await page.getByRole("button", { name: `Ghim ${pin.nameVi}` }).click();
      await expect(page.getByText("Đã ghim (1)")).toBeVisible();
      await page
        .getByRole("button", { name: `Loại ${removal.nameVi}` })
        .click();
      await expect(page.getByText("Đã loại (1)")).toBeVisible();
      const { selection } = await readProposal(token, sessionId, runId);
      expect(selection).toMatchObject({
        pinnedPlaceIds: [pinId],
        removedPlaceIds: [removalId],
      });

      await scripted(scriptedDraft);
      const confirm = () =>
        planningApi<{ runId: string }>(
          token,
          "POST",
          `/planning-sessions/${sessionId}/agent-runs/${runId}/confirmation`,
          { selectionRevision: selection!.selectionRevision },
        );
      const answers = await Promise.all([confirm(), confirm()]);
      await attachEvidence(
        "concurrent confirmations",
        answers.map((answer) => answer.status),
      );
      for (const answer of answers) {
        expect([200, 202]).toContain(answer.status);
        expect(answer.body.runId).toBe(runId);
      }
      expect(answers.map((answer) => answer.status)).toContain(202);

      const { state, run } = await waitForRunToEnd(sessionId);
      expect(state.runs).toHaveLength(1);
      if (!isRealModel) {
        const { pending, requests } = await getModelState();
        expect(pending).toBe(0);
        expect(requests.filter((r) => r.stage === "draft")).toHaveLength(1);
      }
      const evidence = await runEvidenceSince(mark);
      const result = await expectCheckedEnd(
        page,
        token,
        sessionId,
        run,
        evidence,
      );
      await attachEvidence("result", {
        state: run.state,
        outcome: run.outcome,
        toolAttempts: run.toolAttempts,
        repairRounds: run.repairRounds,
        processingMs: run.processingMs,
        places: resultPlaceIds(result),
        validation: result.validation,
      });
      const places = resultPlaceIds(result);
      expect(places).toContain(pinId);
      expect(places).not.toContain(removalId);
      for (const place of places) expect(candidateIds).toContain(place);
      await adoptResult(page, sessionId, run);
    });

    await test.step("AC-07: Minh cannot read the draft before Save", async () => {
      const refused = await planningApi(
        minhToken,
        "GET",
        `/planning-sessions/${sessionId}`,
      );
      expect(refused.status).toBe(404);
      const other = await sessions.open(minh);
      await other.page.goto(`/plans/${sessionId}`);
      await expect(
        other.page.getByRole("heading", { name: "Không tìm thấy kế hoạch" }),
      ).toBeVisible();
    });

    await test.step("AC-06: editing one checked selection keeps the estimate the backend sum", async () => {
      const draft = await readSessionDraft(token, sessionId);
      const places = draft.itinerary
        .flatMap((day) => day.stops)
        .map((stop) => asJourneyPlace(stop.place));
      expect(places.length).toBeGreaterThan(0);
      const totals = [await expectEstimateOfSelections(page, token, sessionId)];
      const undo = await toggleFirstOpenOption(page, places, linh.displayName);
      totals.push(await expectEstimateOfSelections(page, token, sessionId));
      await undo();
      totals.push(await expectEstimateOfSelections(page, token, sessionId));
      await attachEvidence("estimates before, after and undone", totals);
      expect(totals[2]).toBe(totals[0]);
      expect((await evaluate(token, sessionId)).saveable).toBe(true);
    });

    await test.step("AC-06: under the forecast outage, Save reports a forecast warning", async () => {
      const evaluation = await addOutdoorStop(page, token, sessionId, [
        linh.displayName,
        minh.displayName,
      ]);
      expect(codes(evaluation.warnings)).toContain("forecastUnavailable");
      expect(evaluation.saveable).toBe(true);
      await expect(
        reviewPanel(page).getByRole("heading", { name: /cảnh báo$/ }),
      ).toBeVisible();
    });

    await test.step("AC-06: Save is refused after an option in the draft is retired", async () => {
      // The reviewed draft is submitted against the release without it.
      await retireSelectedOption(sessionId);
      const answer = await submitSave(page);
      expect(answer.status).toBe(422);
      expect(answer.body).toContain("optionNotInRelease");
      expect((await getPlanningSessionState(sessionId))!.scheduleCount).toBe(0);
      await page.reload();
      await expect(
        reviewPanel(page).getByRole("button", { name: "Lưu lịch trình" }),
      ).toBeDisabled();
      expect(codes((await evaluate(token, sessionId)).violations)).toContain(
        "optionNotInRelease",
      );
      await restoreRelease();
      await activatePricedRelease();
    });

    await test.step("AC-07: two concurrent Saves return one schedule that Minh reads", async () => {
      let evaluation: Evaluation | null = null;
      await expect
        .poll(async () => {
          evaluation = await evaluate(token, sessionId);
          return codes(evaluation.violations);
        })
        .toEqual([]);
      const key = randomUUID();
      const save = () =>
        planningApi<{ scheduleId: string }>(
          token,
          "POST",
          "/schedules",
          saveBody(sessionId, evaluation!),
          { "Idempotency-Key": key },
        );
      const answers = await Promise.all([save(), save()]);
      expect(answers.map((answer) => answer.status).sort()).toEqual([200, 201]);
      const scheduleId = answers[0]!.body.scheduleId;
      expect(answers[1]!.body.scheduleId).toBe(scheduleId);

      const saved = (await getPlanningScheduleState(scheduleId))!;
      expect(saved.schedules).toHaveLength(1);
      const [revision] = saved.schedules[0]!.revisions;
      expect(revision).toMatchObject({ originatingRunId: runId });
      expect(revision!.warnings).toContainEqual(
        expect.objectContaining({ code: "forecastUnavailable" }),
      );

      const read = await planningApi(
        minhToken,
        "GET",
        `/schedules/${scheduleId}`,
      );
      expect(read.status).toBe(200);
      const reader = await sessions.open(minh);
      await reader.page.goto(`/schedules/${scheduleId}`);
      await expect(
        reader.page.getByText(new RegExp(`bởi ${linh.displayName}$`)),
      ).toBeVisible();
    });

    await test.step("AC-07: the metered model calls are the calls the run recorded", async () => {
      await expectMeteredCallsMatchRun(mark, sessionId);
    });
  });
});
