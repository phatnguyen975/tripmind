import { expect, type Locator, type Page } from "@playwright/test";
import {
  getPlanningSessionState,
  type PlanningState,
} from "./journeyHarness.js";
import { planningApi } from "./planning.js";

/** hcm-r1 places the planning journeys use, with their Vietnamese names. */
export const PLACES = {
  /** Outdoor walking street, open all day: the starting point. */
  nguyenHue: { id: "p017", name: "Phố đi bộ Nguyễn Huệ", search: "Nguyễn Huệ" },
  /** Indoor, open 07:00–19:00 every day, 45 minutes. */
  postOffice: {
    id: "p014",
    name: "Bưu điện Trung tâm Sài Gòn",
    search: "Bưu điện Trung tâm",
  },
  /** Outdoor in the main forecast cell, open 08:00–11:00 and 14:00–16:00. */
  cathedral: {
    id: "p015",
    name: "Nhà thờ Đức Bà Sài Gòn",
    search: "Nhà thờ Đức Bà",
  },
  /** Outdoor in its own forecast cell, open all day, 45 minutes, free. */
  starlightBridge: { id: "p024", name: "Cầu Ánh Sao", search: "Cầu Ánh Sao" },
  /** Outdoor in another forecast cell, open 08:00–18:00, 90 minutes, free. */
  buuLong: { id: "p035", name: "Chùa Bửu Long", search: "Bửu Long" },
  /** Indoor, open 07:00–18:00 every day, 120 minutes. */
  palace: { id: "p013", name: "Dinh Độc Lập", search: "Dinh Độc Lập" },
} as const satisfies Record<string, JourneyPlace>;

/** A place a journey drives through the picker. */
export interface JourneyPlace {
  id: string;
  /** The Vietnamese name, or its leading part, as the planner shows it. */
  name: string;
  /** What to type in the picker to find it. */
  search: string;
}

export interface StartPlanOptions {
  /** The group to plan for, by its name; omit for an individual trip. */
  groupName?: string;
  /** The first trip date, `YYYY-MM-DD`. */
  date: string;
  /** Plan with AI instead of by hand. */
  agent?: boolean;
  /** The individual budget in VND; ignored for a group trip. */
  budgetVnd?: number;
  /** The place each day starts from; the walking street by default. */
  startingPlace?: JourneyPlace;
}

/**
 * Starts a one-day plan through the New plan form, as a member does, and
 * returns the new planning session's ID from the planner's address.
 */
export async function startPlanThroughForm(
  page: Page,
  {
    groupName,
    date,
    agent,
    budgetVnd,
    startingPlace = PLACES.nguyenHue,
  }: StartPlanOptions,
): Promise<string> {
  await page.goto("/plans/new");
  await expect(
    page.getByRole("heading", { level: 1, name: "Lập kế hoạch mới" }),
  ).toBeVisible();

  if (agent) {
    await page.getByRole("radio", { name: "Lập lịch với AI" }).check();
  }
  if (groupName) {
    await page.getByRole("radio", { name: "Một nhóm" }).check();
    await page.getByRole("radio", { name: new RegExp(groupName) }).check();
  } else {
    await page.getByRole("radio", { name: "Một mình tôi" }).check();
  }
  await page.getByLabel("Ngày bắt đầu").fill(date);

  const start = page.getByRole("combobox", { name: /Điểm xuất phát/ });
  await start.fill(startingPlace.search);
  await page.getByRole("option", { name: startingPlace.name }).click();

  if (!groupName) {
    await page
      .getByLabel("Ngân sách của bạn (VND)")
      .fill(String(budgetVnd ?? 1_000_000));
  }
  await page.getByRole("button", { name: "Bắt đầu lập lịch" }).click();
  await expect(page).toHaveURL(/\/plans\/[0-9a-f-]{36}$/);
  await expect(
    page.getByRole("heading", { level: 1, name: "Lập lịch trình" }),
  ).toBeVisible();
  return page.url().split("/").pop() ?? "";
}

/** The stops of a planning session's stored draft, in order, as place IDs. */
export function storedStopOrder(state: PlanningState | null): string[] {
  const draft = state?.session.draft as {
    itinerary?: Array<{ stops?: Array<{ placeId: string }> }>;
  } | null;
  return (draft?.itinerary ?? []).flatMap((day) =>
    (day.stops ?? []).map((stop) => stop.placeId),
  );
}

/** The stored start and end minute of each stop, in order. */
export function storedStopTimes(
  state: PlanningState | null,
): Array<{ placeId: string; startMinute: number; endMinute: number }> {
  const draft = state?.session.draft as {
    itinerary?: Array<{
      stops?: Array<{
        placeId: string;
        startMinute: number;
        endMinute: number;
      }>;
    }>;
  } | null;
  return (draft?.itinerary ?? []).flatMap((day) => day.stops ?? []);
}

/** Waits until the stored draft satisfies the check, and returns that state. */
export async function waitForStoredDraft(
  sessionId: string,
  describe: string,
  check: (state: PlanningState) => boolean,
): Promise<PlanningState> {
  let latest: PlanningState | null = null;
  await expect
    .poll(
      async () => {
        latest = await getPlanningSessionState(sessionId);
        return latest !== null && check(latest);
      },
      { message: describe, timeout: 15_000 },
    )
    .toBe(true);
  return latest as unknown as PlanningState;
}

/** Adds a stop through the place picker and waits until the draft is stored. */
export async function addStopThroughPicker(
  page: Page,
  sessionId: string,
  place: JourneyPlace,
): Promise<void> {
  const before = storedStopOrder(await getPlanningSessionState(sessionId));
  await page.getByRole("button", { name: "Thêm điểm dừng" }).click();
  const picker = page.getByRole("dialog", { name: "Chọn địa điểm" });
  await picker
    .getByRole("searchbox", { name: "Tìm địa điểm" })
    .fill(place.search);
  await picker.getByRole("button", { name: new RegExp(place.name) }).click();
  await expect(picker).toBeHidden();
  await waitForStoredDraft(
    sessionId,
    `${place.id} is stored as stop ${before.length + 1}`,
    (state) => storedStopOrder(state).length === before.length + 1,
  );
}

/** The card of the stop at the place, in the planner's itinerary. */
export function stopCard(page: Page, place: JourneyPlace): Locator {
  return page
    .getByTestId("planner-itinerary")
    .getByRole("listitem")
    .filter({ has: page.getByRole("heading", { name: place.name }) });
}

/** Sets a stop's start time (`HH:MM`) and waits until the edit is stored. */
export async function setStopStart(
  page: Page,
  sessionId: string,
  place: JourneyPlace,
  time: string,
): Promise<void> {
  const [hours, minutes] = time.split(":").map(Number);
  const minute = hours! * 60 + minutes!;
  const field = stopCard(page, place).getByLabel("Giờ bắt đầu");
  await field.fill(time);
  await field.press("Enter");
  await waitForStoredDraft(
    sessionId,
    `${place.id} starts at ${time}`,
    (state) =>
      storedStopTimes(state).some(
        (stop) => stop.placeId === place.id && stop.startMinute === minute,
      ),
  );
}

/**
 * The stop headings of the itinerary, from the first stop to the last. Assert
 * on it with `toHaveText`, which waits for the planner to load the draft.
 */
export function shownStopHeadings(page: Page): Locator {
  return page
    .getByTestId("planner-itinerary")
    .getByRole("listitem")
    .getByRole("heading", { level: 3 });
}

/** The Spending and checks panel of the planner. */
export function reviewPanel(page: Page): Locator {
  return page.getByRole("region", { name: "Chi phí và kiểm tra" });
}

export interface ViolationThenSave {
  /** The stop that is moved into and out of its place's closed hours. */
  place: JourneyPlace;
  /** A start time that runs the visit past the place's closing time. */
  violatingStart: string;
  /** A start time inside the place's opening hours. */
  correctedStart: string;
  /** The member's access token, for the direct Save that must be refused. */
  token: string;
}

interface SessionEvaluation {
  saveable: boolean;
  inputRevision: number;
  draftRevision: number;
  estimateDigest: string;
  violations: Array<{ code: string; message: string }>;
}

/**
 * Drives the correction journey of one session: an opening-period violation
 * is shown as text and Save is refused, in the browser and directly over
 * HTTP; the stop is then corrected and the schedule is saved. Returns the
 * ID of the saved schedule after checking the persisted state.
 */
export async function violateRefuseCorrectAndSave(
  page: Page,
  sessionId: string,
  { place, violatingStart, correctedStart, token }: ViolationThenSave,
): Promise<string> {
  await setStopStart(page, sessionId, place, violatingStart);

  // The violation is text, in the review panel and on the stop itself.
  const review = reviewPanel(page);
  await expect(
    review.getByRole("heading", { level: 3, name: "1 vấn đề cần sửa" }),
  ).toBeVisible();
  const violation = review.locator('[data-tone="violation"]');
  await expect(violation).toHaveCount(1);
  const message = (
    await violation.getByRole("paragraph").first().innerText()
  ).trim();
  expect(message).not.toBe("");
  await expect(
    stopCard(page, place).locator('[data-tone="violation"]'),
  ).toContainText(message);

  // Save is refused in the browser: the button is disabled and says why.
  const save = review.getByRole("button", { name: "Lưu lịch trình" });
  await expect(save).toBeDisabled();
  await expect(
    review.getByText("Hãy sửa các vấn đề trên để lưu lịch trình."),
  ).toBeVisible();

  // And it is refused by the API when sent directly: nothing is saved.
  const evaluation = await planningApi<SessionEvaluation>(
    token,
    "GET",
    `/planning-sessions/${sessionId}/evaluation`,
  );
  expect(evaluation.status).toBe(200);
  expect(evaluation.body.saveable).toBe(false);
  expect(evaluation.body.violations.map((v) => v.code)).toEqual([
    "openingPeriod",
  ]);
  const refused = await planningApi<{ type?: string }>(
    token,
    "POST",
    "/schedules",
    {
      sessionId,
      inputRevision: evaluation.body.inputRevision,
      draftRevision: evaluation.body.draftRevision,
      estimateDigest: evaluation.body.estimateDigest,
    },
    { "Idempotency-Key": `refused-${sessionId}` },
  );
  expect(refused.status).toBe(422);
  expect(JSON.stringify(refused.body)).toContain("schedule-invalid");
  const refusedState = await getPlanningSessionState(sessionId);
  expect(refusedState?.session.state).toBe("open");
  expect(refusedState?.scheduleCount).toBe(0);
  expect(refusedState?.schedules).toEqual([]);

  // The stop is corrected and the schedule is saved.
  await setStopStart(page, sessionId, place, correctedStart);
  await expect(review.getByText("Không có vấn đề nào")).toBeVisible();
  await expect(save).toBeEnabled();
  await save.click();
  const dialog = page.getByRole("dialog", {
    name: "Xem lại và lưu lịch trình",
  });
  await dialog.getByRole("button", { name: "Lưu lịch trình" }).click();
  await expect(page).toHaveURL(/\/schedules\/[0-9a-f-]{36}$/);
  await expect(
    page.getByText("Đã lưu lịch trình", { exact: false }).first(),
  ).toBeVisible();
  const scheduleId = page.url().split("/").pop() ?? "";

  // Persisted state shows exactly one saved schedule for the session.
  const saved = await getPlanningSessionState(sessionId);
  expect(saved?.session.state).toBe("saved");
  expect(saved?.scheduleCount).toBe(1);
  expect(saved?.saveRequestCount).toBe(1);
  expect(saved?.schedules).toHaveLength(1);
  expect(saved?.schedules[0]?.scheduleId).toBe(scheduleId);
  expect(saved?.events.filter((e) => e.kind === "save_accepted")).toHaveLength(
    1,
  );
  return scheduleId;
}

/**
 * Opens Save from the planner's review panel, confirms it in the dialog and
 * returns the ID of the saved schedule from the schedule page's address.
 */
export async function saveScheduleFromPlanner(page: Page): Promise<string> {
  const save = reviewPanel(page).getByRole("button", {
    name: "Lưu lịch trình",
  });
  await expect(save).toBeEnabled();
  await save.click();
  const dialog = page.getByRole("dialog", {
    name: "Xem lại và lưu lịch trình",
  });
  await dialog.getByRole("button", { name: "Lưu lịch trình" }).click();
  await expect(page).toHaveURL(/\/schedules\/[0-9a-f-]{36}$/);
  return page.url().split("/").pop() ?? "";
}
