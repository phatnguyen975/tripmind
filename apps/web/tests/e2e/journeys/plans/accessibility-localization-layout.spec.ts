import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  setPreferences,
  type Locale,
  type Theme,
} from "../../support/browserChecks.js";
import {
  getOpenMeteoState,
  setOpenMeteoOutage,
} from "../support/journeyHarness.js";
import { PLACES, stopCard, type JourneyPlace } from "../support/plannerPage.js";
import {
  individualStartBody,
  planningApi,
  stop,
  tripDate,
} from "../support/planning.js";
import {
  apiAccessToken,
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
  type SyntheticAccount,
} from "../support/travelGroups.js";

const WIDTHS = [320, 390, 768, 1024, 1440] as const;

/** Every screen TS-08 covers for this ticket. */
const SCREENS = [
  "start-form-individual",
  "start-form-group",
  "my-plans-drafts",
  "my-plans-saved",
  "individual-planner",
  "group-planner",
  "save-dialog",
  "saved-schedule-over-budget",
] as const;
type Screen = (typeof SCREENS)[number];

const COPY = {
  vi: { resume: "Tiếp tục", overBudget: "Vượt ngân sách" },
  en: { resume: "Resume", overBudget: "Over budget" },
} as const;

interface Scenario {
  minh: SyntheticAccount;
  individualId: string;
  groupSessionId: string;
  scheduleId: string;
  /** Sets the group budget, as the organizer does. */
  setGroupBudget: (vnd: number) => Promise<void>;
}

/** Fails on any WCAG 2.0–2.2 A or AA violation, whatever its impact. */
async function expectNoViolations(page: Page, state: string) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(
    results.violations.map((v) => ({
      id: v.id,
      impact: v.impact,
      nodes: v.nodes.map((n) => n.target),
    })),
    state,
  ).toEqual([]);
}

async function putDraft(
  token: string,
  sessionId: string,
  date: string,
  stops: Array<ReturnType<typeof stop>>,
) {
  const res = await planningApi(
    token,
    "PUT",
    `/planning-sessions/${sessionId}/draft`,
    { draftRevision: 1, itinerary: [{ date, stops }] },
  );
  expect(res.status).toBe(200);
}

/**
 * Prepares, over HTTP, what the screens show: Minh has an individual draft
 * with a travel-gap violation, an open group draft, and a saved group
 * schedule that the organizer's lower budget has made over budget.
 */
async function buildScenario(): Promise<Scenario> {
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
  expect(
    (
      await groupsApi(token(linh), "PATCH", `/groups/${groupId}`, {
        groupBudgetVnd: 3_000_000,
      })
    ).status,
  ).toBe(200);

  const individualDay = tripDate(2);
  const individual = await planningApi<{ sessionId: string }>(
    token(minh),
    "POST",
    "/planning-sessions",
    individualStartBody(individualDay),
  );
  expect(individual.status).toBe(201);
  // The palace follows the post office at once: a travel-gap violation.
  await putDraft(token(minh), individual.body.sessionId, individualDay, [
    stop(PLACES.postOffice.id, 480, 525),
    stop(PLACES.palace.id, 525, 645),
  ]);

  const groupDay = tripDate(3);
  const startGroup = async () => {
    const started = await planningApi<{ sessionId: string }>(
      token(minh),
      "POST",
      "/planning-sessions",
      {
        scope: "group",
        groupId,
        days: individualStartBody(groupDay).days,
        startingPlaceId: PLACES.nguyenHue.id,
      },
    );
    expect(started.status).toBe(201);
    await putDraft(token(minh), started.body.sessionId, groupDay, [
      stop(PLACES.postOffice.id, 540, 585),
      stop(PLACES.palace.id, 660, 780),
    ]);
    return started.body.sessionId;
  };
  const groupSessionId = await startGroup();
  const toSave = await startGroup();
  const evaluation = await planningApi<{
    saveable: boolean;
    inputRevision: number;
    draftRevision: number;
    estimateDigest: string;
  }>(token(minh), "GET", `/planning-sessions/${toSave}/evaluation`);
  expect(evaluation.body.saveable).toBe(true);
  const saved = await planningApi<{ scheduleId: string }>(
    token(minh),
    "POST",
    "/schedules",
    {
      sessionId: toSave,
      inputRevision: evaluation.body.inputRevision,
      draftRevision: evaluation.body.draftRevision,
      estimateDigest: evaluation.body.estimateDigest,
    },
    { "Idempotency-Key": `a11y-${toSave}` },
  );
  expect(saved.status).toBe(201);
  const setGroupBudget = async (vnd: number) => {
    const res = await groupsApi(token(linh), "PATCH", `/groups/${groupId}`, {
      groupBudgetVnd: vnd,
    });
    expect(res.status).toBe(200);
  };
  // The organizer's lower budget makes the saved schedule over budget, and
  // the open group draft too.
  await setGroupBudget(100_000);

  return {
    setGroupBudget,
    minh,
    individualId: individual.body.sessionId,
    groupSessionId,
    scheduleId: saved.body.scheduleId,
  };
}

/** The group planner, whatever the draft's problems; waits for its stops. */
async function openGroupPlanner(page: Page, scenario: Scenario) {
  await page.goto(`/plans/${scenario.groupSessionId}`);
  await expect(page.locator("[data-stop-id]")).toHaveCount(2);
}

/** Opens a screen and waits until it shows its content. */
async function openScreen(
  page: Page,
  screen: Screen,
  locale: Locale,
  scenario: Scenario,
): Promise<boolean> {
  const copy = COPY[locale];
  switch (screen) {
    case "start-form-individual":
      await page.goto("/plans/new");
      await expect(page.locator("#start-date")).toBeVisible();
      return true;
    case "start-form-group":
      await page.goto("/plans/new");
      await page.locator('input[name="scope"]').nth(1).check();
      await expect(page.locator('input[name="group"]').first()).toBeVisible();
      return true;
    case "my-plans-drafts":
      await page.goto("/plans?tab=drafts");
      await expect(page.getByText(copy.resume).first()).toBeVisible();
      return true;
    case "my-plans-saved":
      await page.goto("/plans?tab=saved");
      await expect(page.getByText(copy.overBudget).first()).toBeVisible();
      return true;
    case "individual-planner":
      await page.goto(`/plans/${scenario.individualId}`);
      await expect(page.locator("[data-stop-id]")).toHaveCount(2);
      // The travel gap is shown as text on the stop and in the review panel.
      await expect(
        page.locator('[data-tone="violation"]').first(),
      ).toBeVisible();
      return true;
    case "group-planner":
      await openGroupPlanner(page, scenario);
      return true;
    case "save-dialog":
      // Within the budget again, the draft has no problems and can be saved.
      await scenario.setGroupBudget(3_000_000);
      await openGroupPlanner(page, scenario);
      await expect(
        page.locator('[data-focus-key="review-save"]'),
      ).toBeEnabled();
      await page.locator('[data-focus-key="review-save"]').click();
      await expect(page.getByRole("dialog")).toBeVisible();
      return true;
    case "saved-schedule-over-budget":
      await scenario.setGroupBudget(100_000);
      await page.goto(`/schedules/${scenario.scheduleId}`);
      await expect(
        page.getByRole("region", { name: copy.overBudget }),
      ).toBeVisible();
      return true;
  }
}

/** Outdoor, free or cheap places, each in its own forecast cell. */
const OUTAGE_PLACES = [
  { ...PLACES.starlightBridge, cell: "10.7,106.7" },
  { ...PLACES.buuLong, cell: "10.9,106.8" },
  {
    id: "p047",
    name: "Công viên Văn hóa Đầm Sen",
    search: "Đầm Sen",
    cell: "10.8,106.6",
  },
  {
    id: "p050",
    name: "Công viên Grand Park (VinWonders Grand Park)",
    search: "Grand Park",
    cell: "10.8,106.8",
  },
] as const;

/** Checks the planner of the draft with three stops, by keyboard only. */
async function keyboardReorder(
  page: Page,
  outdoor: JourneyPlace,
  scheduleId: string,
) {
  // Violations and warnings are text, in the panel and on their stops.
  for (const tone of ["violation", "warning"] as const) {
    const notes = page.locator(`[data-tone="${tone}"]`);
    await expect(notes.first()).toBeVisible();
    for (const text of await notes.allInnerTexts()) {
      expect(text.trim().length).toBeGreaterThan(10);
    }
  }
  await expect(
    stopCard(page, outdoor).locator('[data-tone="warning"]'),
  ).toHaveCount(1);

  // Place names, without the screen-reader prefix, in a comparable form.
  const comparable = (text: string) =>
    text
      .replace(/^.*:\s*/, "")
      .normalize("NFC")
      .replace(/\s+/g, " ")
      .trim();
  const names = async () =>
    (await page.locator("[data-stop-id] h3").allInnerTexts()).map(comparable);

  // Tab from the palace's duration field to its Up control.
  await stopCard(page, PLACES.palace).getByLabel("Thời lượng (phút)").focus();
  const focusedLabel = () =>
    page.evaluate(
      () => document.activeElement?.getAttribute("aria-label") ?? "",
    );
  for (let presses = 0; presses < 12; presses++) {
    if ((await focusedLabel()) === `Chuyển ${PLACES.palace.name} lên`) break;
    await page.keyboard.press("Tab");
  }
  expect(await focusedLabel()).toBe(`Chuyển ${PLACES.palace.name} lên`);

  // Enter on the Up control moves the stop, and focus follows the stop.
  const order = (...places: string[]) => places.map(comparable);
  await page.keyboard.press("Enter");
  await expect
    .poll(names)
    .toEqual(order(PLACES.palace.name, PLACES.postOffice.name, outdoor.name));
  // The palace is now first, at the edge, so focus goes to its Down control.
  const focused = page.locator(":focus");
  await expect(focused).toHaveAttribute(
    "aria-label",
    `Chuyển ${PLACES.palace.name} xuống`,
  );
  await expect(
    page.locator("[data-stop-id]").first().locator(":focus"),
  ).toHaveCount(1);
  await expect(page.getByTestId("planner-announcer")).toContainText(
    `Đã chuyển ${PLACES.palace.name}.`,
  );
  // The focus is visible, not only present.
  const ring = await focused.evaluate((element) => {
    const style = getComputedStyle(element);
    return {
      outlineStyle: style.outlineStyle,
      outlineWidth: parseFloat(style.outlineWidth),
      boxShadow: style.boxShadow,
    };
  });
  expect(
    (ring.outlineStyle !== "none" && ring.outlineWidth > 0) ||
      ring.boxShadow !== "none",
    JSON.stringify(ring),
  ).toBe(true);

  // Space on the Down control moves it back; focus follows it again.
  await page.keyboard.press("Space");
  await expect
    .poll(names)
    .toEqual(order(PLACES.postOffice.name, PLACES.palace.name, outdoor.name));
  await expect(
    page.locator("[data-stop-id]").nth(1).locator(":focus"),
  ).toHaveAttribute("aria-label", `Chuyển ${PLACES.palace.name} xuống`);

  // The saved group schedule shows its over-budget status as text.
  await page.goto(`/schedules/${scheduleId}`);
  const status = page.getByRole("region", { name: "Vượt ngân sách" });
  await expect(status).toBeVisible();
  await expect(status).toContainText("Tổng chi phí vượt ngân sách nhóm");
  await expect(status).toContainText(/Ngân sách nhóm hiện tại 100\.000\s₫/);
}

test.describe("Planner accessibility, localization and layout on the live stack (FEAT-004-T11.7)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["vi", "dark"],
    ["en", "light"],
    ["en", "dark"],
  ] as const satisfies ReadonlyArray<readonly [Locale, Theme]>) {
    test(`T11.7-AC-01: axe reports no violation on the planning screens in ${locale} ${theme}`, async () => {
      test.setTimeout(120_000);
      const scenario = await buildScenario();
      const { page } = await sessions.open(scenario.minh);
      await setPreferences(page, locale, theme);
      const checked: Screen[] = [];
      for (const screen of SCREENS) {
        if (await openScreen(page, screen, locale, scenario)) {
          // The preferences are in effect, so the check covers what it claims.
          await expect(page.locator("html")).toHaveAttribute("lang", locale);
          await expect(page.locator("html")).toHaveAttribute(
            "data-theme",
            theme,
          );
          await expectNoViolations(page, `${screen} in ${locale} ${theme}`);
          checked.push(screen);
        }
      }
      expect(checked).toEqual([...SCREENS]);
    });
  }

  test("T11.7-AC-02: the planning screens do not overflow at five widths nor at 320 px with enlarged text", async () => {
    test.setTimeout(120_000);
    const scenario = await buildScenario();
    const { page } = await sessions.open(scenario.minh);
    const checked: Screen[] = [];
    for (const screen of SCREENS) {
      await page.setViewportSize({ width: 1280, height: 800 });
      if (!(await openScreen(page, screen, "vi", scenario))) continue;
      for (const width of WIDTHS) {
        await page.setViewportSize({ width, height: 800 });
        await expectNoOverflow(page);
      }
      // At 320 px with the text enlarged to 200%.
      await page.setViewportSize({ width: 320, height: 800 });
      await page.addStyleTag({ content: "html { font-size: 200% }" });
      await expectNoOverflow(page);
      checked.push(screen);
    }
    expect(checked).toEqual([...SCREENS]);
  });

  test("T11.7-AC-03: a stop is reordered with the keyboard only, focus follows it, and problems, warnings and over-budget status are text", async () => {
    test.setTimeout(120_000);
    const scenario = await buildScenario();
    const token = await apiAccessToken(scenario.minh);
    const { page } = await sessions.open(scenario.minh);

    // A draft with a travel gap (violation) and an outdoor stop whose forecast
    // is unavailable (warning). The outage stays on until the test ends, so no
    // forecast is cached for the cell; the cell is one no earlier journey of
    // the run fetched.
    const { cachedCells } = await getOpenMeteoState();
    const outdoor = OUTAGE_PLACES.find(
      (candidate) => !cachedCells.includes(candidate.cell),
    );
    if (!outdoor) throw new Error("Every outage cell is cached in this run.");
    const day = tripDate(2);
    const started = await planningApi<{ sessionId: string }>(
      token,
      "POST",
      "/planning-sessions",
      individualStartBody(day),
    );
    expect(started.status).toBe(201);
    const sessionId = started.body.sessionId;
    try {
      await setOpenMeteoOutage(true);
      await putDraft(token, sessionId, day, [
        stop(PLACES.postOffice.id, 480, 525),
        stop(PLACES.palace.id, 525, 645),
        stop(outdoor.id, 840, 885),
      ]);
      await page.goto(`/plans/${sessionId}`);
      await expect(page.locator("[data-stop-id]")).toHaveCount(3);
      await keyboardReorder(page, outdoor, scenario.scheduleId);
    } finally {
      await setOpenMeteoOutage(false);
    }
  });
});
