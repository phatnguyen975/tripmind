import { randomUUID } from "node:crypto";
import { expect, type Locator, type Page } from "@playwright/test";
import { PLACES } from "./plannerPage.js";
import { individualStartBody, planningApi, stop } from "./planning.js";
import {
  apiAccessToken,
  controlRequest,
  groupsApi,
  prepareGroup,
  seedAccount,
  type ControlResponse,
  type SyntheticAccount,
} from "./travelGroups.js";

export interface BackdatedSchedule {
  scheduleId: string;
  startDate: string;
  endDate: string;
}

/**
 * Moves a saved schedule's trip dates so that its last one falls that many
 * days before the backend's current date.
 */
export async function backdateSchedule(
  scheduleId: string,
  days: number,
): Promise<ControlResponse<BackdatedSchedule>> {
  return controlRequest("/stop-feedback/schedules/backdate", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ scheduleId, days }),
  });
}

/** Deletes one account's membership of a group; no product operation does. */
export async function removeGroupMember(
  groupId: string,
  email: string,
): Promise<ControlResponse<never>> {
  return controlRequest("/groups/remove-member", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ groupId, email }),
  });
}

export type ReportReason = "closed" | "wrong_price" | "too_far" | "poor_fit";

// The pages are matched in both languages, so a journey may run in either.
const REASON_LABELS: Record<ReportReason, RegExp> = {
  closed: /^(Đã đóng cửa|Closed)$/,
  wrong_price: /^(Sai giá|Wrong price)$/,
  too_far: /^(Quá xa|Too far away)$/,
  poor_fit: /^(Không phù hợp|Poor fit)$/,
};

/**
 * Opens the report dialog of the stop at the place, on the saved schedule that
 * the page shows. The name is the one shown in the page's language.
 */
export async function openReportDialog(
  page: Page,
  placeName: string,
): Promise<Locator> {
  const place = placeName.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  await page
    .getByRole("button", { name: new RegExp(`^(Báo cáo|Report) ${place}$`) })
    .click();
  const dialog = page.getByRole("dialog", {
    name: new RegExp(`^(Báo cáo điểm dừng|Report scheduled stop): ${place}$`),
  });
  await expect(dialog).toBeVisible();
  return dialog;
}

/** Reports the stop through its dialog and waits for the confirmation. */
export async function reportStop(
  page: Page,
  { placeName, reason }: { placeName: string; reason: ReportReason },
): Promise<void> {
  const dialog = await openReportDialog(page, placeName);
  await dialog.getByRole("radio", { name: REASON_LABELS[reason] }).check();
  await dialog
    .getByRole("button", { name: /^(Gửi báo cáo|Submit report)$/ })
    .click();
  await expect(dialog).toBeHidden();
  await expect(
    page
      .getByText(/Đã ghi nhận báo cáo điểm dừng\.|Stop report recorded\./)
      .first(),
  ).toBeVisible();
}

// The openers below wait only for the page heading, so a journey can also open
// a page that denies the visitor.
async function openPage(page: Page, path: string): Promise<void> {
  await page.goto(path);
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
}

export async function openMyStopReports(page: Page): Promise<void> {
  await openPage(page, "/stop-reports");
}

/** Opens a saved schedule and returns its section of stop reports. */
export async function openScheduleReports(
  page: Page,
  scheduleId: string,
): Promise<Locator> {
  await openPage(page, `/schedules/${scheduleId}`);
  return page.getByRole("region", {
    name: /^(Báo cáo trên lịch trình này|Reports on this schedule)$/,
  });
}

/** Opens the administrator queue with the filters its address can carry. */
export async function openAdminStopReports(
  page: Page,
  filters: Partial<
    Record<"reason" | "mode" | "scheduleId" | "runId", string>
  > = {},
): Promise<void> {
  const query = new URLSearchParams(filters).toString();
  await openPage(page, `/admin/stop-reports${query ? `?${query}` : ""}`);
}

export async function openAdminStopReport(
  page: Page,
  reportId: string,
): Promise<void> {
  await openPage(page, `/admin/stop-reports/${reportId}`);
}

export interface DraftOptions {
  /** Plan for this group; omit for an individual trip. */
  groupId?: string;
  /** The members on the trip; the whole group by default. */
  participantIds?: string[];
  /** The one visit of each date; a morning at the post office by default. */
  visit?: { placeId: string; startMinute: number; endMinute: number };
}

/**
 * Drafts a plan over HTTP with one visit on each of the given consecutive
 * dates, and returns the planning session's ID. Nothing is saved.
 */
export async function draftStopPlan(
  token: string,
  dates: string[],
  {
    groupId,
    participantIds,
    visit = { placeId: PLACES.postOffice.id, startMinute: 540, endMinute: 585 },
  }: DraftOptions = {},
): Promise<string> {
  const days = individualStartBody(dates[0]!).days as Array<{ date: string }>;
  const session = await planningApi<{ sessionId: string }>(
    token,
    "POST",
    "/planning-sessions",
    {
      ...(groupId
        ? { scope: "group", groupId }
        : { scope: "individual", individualBudgetVnd: 1_000_000 }),
      days: days.slice(0, dates.length),
      startingPlaceId: PLACES.nguyenHue.id,
    },
  );
  expect(session.status).toBe(201);
  const path = `/planning-sessions/${session.body.sessionId}`;
  let draftRevision = 1;
  if (participantIds) {
    const chosen = await planningApi(token, "PATCH", path, {
      inputRevision: 1,
      participantIds,
    });
    expect(chosen.status).toBe(200);
    draftRevision = 2;
  }
  const drafted = await planningApi(token, "PUT", `${path}/draft`, {
    draftRevision,
    itinerary: dates.map((date) => ({
      date,
      stops: [stop(visit.placeId, visit.startMinute, visit.endMinute)],
    })),
  });
  expect(drafted.status).toBe(200);
  return session.body.sessionId;
}

/** Drafts such a plan, saves it and returns the schedule's ID. */
export async function saveStopSchedule(
  token: string,
  dates: string[],
  options: DraftOptions = {},
): Promise<string> {
  const sessionId = await draftStopPlan(token, dates, options);
  const evaluation = await planningApi<{
    inputRevision: number;
    draftRevision: number;
    estimateDigest: string;
  }>(token, "GET", `/planning-sessions/${sessionId}/evaluation`);
  expect(evaluation.status).toBe(200);
  const saved = await planningApi<{ scheduleId: string }>(
    token,
    "POST",
    "/schedules",
    {
      sessionId,
      inputRevision: evaluation.body.inputRevision,
      draftRevision: evaluation.body.draftRevision,
      estimateDigest: evaluation.body.estimateDigest,
    },
    { "Idempotency-Key": randomUUID() },
  );
  expect(saved.status).toBe(201);
  return saved.body.scheduleId;
}

export interface ListedReport {
  reportId: string;
  revision: number;
  reason: ReportReason;
  reporter: { accountId: string; displayName: string };
  /** Served to administrators only. */
  originatingRunId?: string | null;
  stop: {
    stopId: string;
    dayDate: string;
    startMinute: number;
    endMinute: number;
    place: { placeId: string; nameVi: string };
  };
}

/** Files a report over HTTP on the first stop, and returns the report's ID. */
export async function fileStopReport(
  token: string,
  scheduleId: string,
  reason: ReportReason,
): Promise<string> {
  const schedule = await planningApi<{
    itinerary: Array<{ stops: Array<{ stopId: string }> }>;
  }>(token, "GET", `/schedules/${scheduleId}`);
  const filed = await planningApi<{ reportId: string }>(
    token,
    "POST",
    `/schedules/${scheduleId}/stop-reports`,
    {
      revision: 1,
      stopId: schedule.body.itinerary[0]!.stops[0]!.stopId,
      reason,
    },
  );
  expect(filed.status).toBe(201);
  return filed.body.reportId;
}

/** The schedule's reports as the member reads them, newest first. */
export async function listScheduleReports(
  token: string,
  scheduleId: string,
): Promise<ListedReport[]> {
  const listed = await planningApi<{ items: ListedReport[] }>(
    token,
    "GET",
    `/schedules/${scheduleId}/stop-reports`,
  );
  expect(listed.status).toBe(200);
  return listed.body.items;
}

/**
 * The newest reports of the administrator queue, of one schedule or of every
 * schedule.
 */
export async function listAdminReports(
  adminToken: string,
  scheduleId?: string,
): Promise<ListedReport[]> {
  const query = new URLSearchParams({
    limit: "50",
    ...(scheduleId ? { scheduleId } : {}),
  });
  const listed = await planningApi<{ items: ListedReport[] }>(
    adminToken,
    "GET",
    `/admin/stop-reports?${query}`,
  );
  expect(listed.status).toBe(200);
  return listed.body.items;
}

/** The page's report buttons, one for each stop that can be reported. */
export function reportActions(page: Page): Locator {
  return page.getByRole("button", { name: /^(Báo cáo|Report) / });
}

/** The token of a fresh administrator, who checks what was recorded. */
export async function administratorToken(): Promise<string> {
  return apiAccessToken(await seedAccount("An Admin", "admin"));
}

/** A group with a budget, ready to plan for. */
export async function prepareTripGroup(
  organizer: SyntheticAccount,
  members: SyntheticAccount[],
) {
  const prepared = await prepareGroup("Saigon Weekend", organizer, members);
  const token = (account: SyntheticAccount) =>
    prepared.tokens.get(account.accountId)!;
  const budget = await groupsApi(
    token(organizer),
    "PATCH",
    `/groups/${prepared.groupId}`,
    { groupBudgetVnd: 3_000_000 },
  );
  expect(budget.status).toBe(200);
  return { groupId: prepared.groupId, token };
}

export async function expectNoRunEvidence(page: Page): Promise<void> {
  await expect(page.getByRole("main")).not.toContainText(
    /Run ID|runId|Bằng chứng chạy|Agent Run/i,
  );
}

export interface ReportCard {
  scheduleId: string;
  reason: ReportReason;
}

/**
 * The cards of My Stop Reports, from the top: the schedule each one links to
 * and the reason on it.
 */
export async function readReportCards(page: Page): Promise<ReportCard[]> {
  const cards = await page.getByRole("main").getByRole("listitem").all();
  return Promise.all(
    cards.map(async (card) => {
      const link = card.getByRole("link", {
        name: /^(Quay lại lịch trình|Back to schedule)$/,
      });
      const href = (await link.getAttribute("href"))!;
      const lines = (await card.innerText()).split("\n");
      const reason = (Object.keys(REASON_LABELS) as ReportReason[]).find(
        (key) => lines.some((line) => REASON_LABELS[key].test(line.trim())),
      );
      return { scheduleId: href.split("/").pop()!, reason: reason! };
    }),
  );
}

const MODE_LABELS = {
  manual: /^(Tự lập lịch|Manual planning)$/,
  agent: /^(Lập lịch với AI|Plan with AI)$/,
};

export interface QueueFilters {
  mode?: "manual" | "agent";
  scheduleId?: string;
  runId?: string;
}

/** Opens the administrator queue and applies the filters through its form. */
export async function filterAdminQueue(
  page: Page,
  { mode, scheduleId, runId }: QueueFilters,
): Promise<void> {
  await openAdminStopReports(page);
  if (mode) {
    await page.getByRole("combobox", { name: /^(Chế độ|Mode)/ }).click();
    await page.getByRole("option", { name: MODE_LABELS[mode] }).click();
  }
  if (scheduleId) {
    await page.getByLabel(/^(Mã lịch trình|Schedule ID)/).fill(scheduleId);
  }
  if (runId) await page.getByLabel(/^(Mã chạy|Run ID)/).fill(runId);
  await page
    .getByRole("button", { name: /^(Áp dụng bộ lọc|Apply filters)$/ })
    .click();
}

/**
 * Saves a shared update at revision 1 that replaces the group schedule's one
 * stop with the visit, under a new stop ID.
 */
export async function replaceStop(
  token: string,
  scheduleId: string,
  visit: { placeId: string; startMinute: number; endMinute: number },
): Promise<void> {
  const read = await planningApi<{ itinerary: Array<{ date: string }> }>(
    token,
    "GET",
    `/schedules/${scheduleId}`,
  );
  expect(read.status).toBe(200);
  const itinerary = [
    {
      date: read.body.itinerary[0]!.date,
      stops: [{ stopId: randomUUID(), ...visit, selections: [] }],
    },
  ];
  const review = await planningApi<{ reviewDigest?: string }>(
    token,
    "POST",
    `/schedules/${scheduleId}/evaluation`,
    { revision: 1, itinerary },
  );
  expect(review.status).toBe(200);
  expect(review.body.reviewDigest).toBeTruthy();
  const saved = await planningApi(token, "PATCH", `/schedules/${scheduleId}`, {
    revision: 1,
    itinerary,
    reviewDigest: review.body.reviewDigest,
  });
  expect(saved.status).toBe(200);
}
