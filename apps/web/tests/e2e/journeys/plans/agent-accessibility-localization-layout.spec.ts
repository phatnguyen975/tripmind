import { readFileSync } from "node:fs";
import { expect, test, type Page } from "@playwright/test";
import {
  expectNoDialogOverflow,
  expectNoOverflow,
  expectNoViolations,
  type Locale,
  type Theme,
} from "../../support/browserChecks.js";
import {
  FREE_PLACES,
  proposalTurn,
  queueModelTurns,
  releaseModelTurn,
  resetModel,
  waitForHeldTurn,
  waitForRunState,
  type ModelTurn,
} from "../support/agentHarness.js";
import {
  PLACES,
  reviewPanel,
  setStopStart,
  startPlanThroughForm,
} from "../support/plannerPage.js";
import { tripDate } from "../support/planning.js";
import { MemberSessions, seedAccount } from "../support/travelGroups.js";

const COMBINATIONS = [
  ["vi", "light"],
  ["vi", "dark"],
  ["en", "light"],
  ["en", "dark"],
] as const satisfies ReadonlyArray<readonly [Locale, Theme]>;

const WIDTHS = [320, 390, 768, 1024, 1440] as const;
const DESKTOP = { width: 1280, height: 800 };
/** The width from which the candidates and the decision panel sit abreast. */
const WIDE = 1024;

const museum = "Bảo tàng Phụ nữ Nam Bộ";

/** A generated schedule of the post office, then the museum. */
function draft(date: string, museumStart: string, museumEnd: string) {
  return {
    output: {
      stops: [
        { place: "p014", start: "09:00", end: "09:45" },
        { place: "p005", start: museumStart, end: museumEnd },
      ].map((visit) => ({
        date,
        ...visit,
        items: [{ item: `${visit.place}-m1`, qty: 1, for: ["traveler-1"] }],
      })),
    },
  };
}

/** The museum closes at 11:30, so this visit runs into its break. */
const closedDraft = (date: string): ModelTurn => draft(date, "11:00", "12:00");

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

async function show(page: Page, locale: Locale, theme: Theme) {
  await page.evaluate(
    ([nextLocale, nextTheme]) => {
      window.localStorage.setItem("tripmind-locale", nextLocale);
      window.localStorage.setItem("tripmind-theme", nextTheme);
    },
    [locale, theme],
  );
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", locale);
  await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
}

/**
 * Checks one screen: no WCAG violation in either language and theme, and in
 * each language no horizontal overflow of the page or of an open dialog at five
 * widths nor at 320 px with the text doubled. `reach` waits for the screen, or opens it again after the
 * reload that applies the preferences.
 */
async function checkScreen(
  page: Page,
  reach: () => Promise<void>,
  atWidth?: (width: number) => Promise<void>,
) {
  for (const [locale, theme] of COMBINATIONS) {
    await page.setViewportSize(DESKTOP);
    await show(page, locale, theme);
    await reach();
    await expectNoViolations(page);
    if (theme !== "light") continue;
    for (const width of WIDTHS) {
      await page.setViewportSize({ width, height: 800 });
      await expectNoOverflow(page);
      await expectNoDialogOverflow(page);
      await atWidth?.(width);
    }
    await page.setViewportSize({ width: 320, height: 800 });
    await page.addStyleTag({ content: "html { font-size: 200% }" });
    await expectNoOverflow(page);
    await expectNoDialogOverflow(page);
  }
  await page.setViewportSize(DESKTOP);
  await show(page, "vi", "light");
  await reach();
}

/** Stacked below the wide breakpoint, side by side from it. */
async function expectCandidatesLayout(page: Page, width: number) {
  const cards = await page.locator("ul.grid").boundingBox();
  const panel = await page.locator("aside").boundingBox();
  expect(cards).not.toBeNull();
  expect(panel).not.toBeNull();
  if (width >= WIDE) {
    expect(panel!.x).toBeGreaterThanOrEqual(cards!.x + cards!.width);
  } else {
    expect(panel!.y).toBeGreaterThanOrEqual(cards!.y + cards!.height);
  }
}

const candidateCards = (page: Page) => page.locator("ul.grid > li");

/**
 * Each reload renews the session, and one peer is allowed 30 renewals, so
 * every renewal of these journeys arrives from its own address.
 */
async function renewAsNewPeers(page: Page) {
  let peer = 0;
  await page.route("**/accounts/session/renewal", async (route) => {
    peer += 1;
    await route.continue({
      headers: {
        ...route.request().headers(),
        "x-journey-client-ip": `10.129.${Math.floor(peer / 250)}.${(peer % 250) + 1}`,
      },
    });
  });
}

/** Linh opens an Agent plan for herself. */
async function openPlan(sessions: MemberSessions, date: string) {
  const { page } = await sessions.open(await seedAccount("Linh"));
  await renewAsNewPeers(page);
  const sessionId = await startPlanThroughForm(page, { agent: true, date });
  return { page, sessionId };
}

const findPlaces = (page: Page) =>
  page.getByRole("button", { name: "Tìm địa điểm", exact: true });
const confirmButton = (page: Page) =>
  page.getByRole("button", { name: "Xác nhận và tạo lịch" });

test.describe("Agent planning accessibility, localization and layout (FEAT-006-T12.9)", () => {
  let sessions: MemberSessions;

  test.beforeEach(async ({ browser }) => {
    sessions = new MemberSessions(browser);
    await resetModel();
  });

  test.afterEach(async () => {
    await resetModel();
    await sessions.closeAll();
  });

  test("T12.9-AC-01 & AC-02: every Agent screen passes axe in both languages and themes and fits every width", async () => {
    test.setTimeout(240_000);
    const date = nextHoliday();
    const { page, sessionId } = await openPlan(sessions, date);

    await test.step("start", async () => {
      await checkScreen(page, () =>
        expect(
          page.getByRole("button", { name: /^(Tìm địa điểm|Find places)$/ }),
        ).toBeVisible(),
      );
    });

    await test.step("progress", async () => {
      await queueModelTurns({ ...proposalTurn({ date }), hold: "proposal" });
      await findPlaces(page).click();
      await waitForHeldTurn("proposal");
      await page.goto(`/plans/${sessionId}/agent`);
      await checkScreen(page, () =>
        expect(page.getByRole("progressbar")).toBeVisible(),
      );
      await releaseModelTurn("proposal");
      await waitForRunState(sessionId, "awaiting_confirmation");
    });

    await test.step("proposal", async () => {
      await checkScreen(
        page,
        () => expect(candidateCards(page)).toHaveCount(FREE_PLACES.length),
        (width) => expectCandidatesLayout(page, width),
      );
    });

    await test.step("result", async () => {
      await queueModelTurns(
        closedDraft(date),
        closedDraft(date),
        closedDraft(date),
      );
      await confirmButton(page).click();
      await waitForRunState(sessionId, "limited/repairLimit");
      await checkScreen(page, () =>
        expect(page.locator("[data-adopt]")).toBeVisible(),
      );
    });

    await test.step("adoption", async () => {
      await checkScreen(page, async () => {
        await page.locator("[data-adopt]").click();
        await expect(page.getByRole("dialog")).toBeVisible();
      });
      await page.getByRole("button", { name: "Thay bằng kết quả này" }).click();
      await expect(
        page.getByText("Kết quả đã thay các điểm dừng trong bản nháp.").first(),
      ).toBeVisible();
    });

    await test.step("Save", async () => {
      await page.goto(`/plans/${sessionId}`);
      await setStopStart(
        page,
        sessionId,
        { id: "p005", name: museum, search: museum },
        "10:15",
      );
      const save = page.locator('[data-focus-key="review-save"]');
      await expect(save).toBeEnabled();
      await checkScreen(page, async () => {
        await expect(save).toBeEnabled();
        await save.click();
        await expect(page.getByRole("dialog")).toBeVisible();
      });
    });
  });

  test("T12.9-AC-03: route changes focus the heading, and candidates are controlled by keyboard", async () => {
    const date = tripDate(3);
    const { page, sessionId } = await openPlan(sessions, date);
    await queueModelTurns(proposalTurn({ date }));
    await findPlaces(page).click();
    await waitForRunState(sessionId, "awaiting_confirmation");

    const heading = page.getByRole("heading", { level: 1 });
    const expectArrival = async (title: string, url: string) => {
      await expect(page).toHaveURL(new RegExp(`${url}$`));
      await expect(heading).toHaveText(title);
      await expect(heading).toBeFocused();
      await expect(page).toHaveTitle(`${title} · TripMind`);
    };
    const follow = async (name: string | RegExp) => {
      await page.getByRole("link", { name }).focus();
      await page.keyboard.press("Enter");
    };

    await follow("Xem lượt chạy");
    await expectArrival("Lượt lập lịch với AI", `/plans/${sessionId}/agent`);
    await follow("Về kế hoạch");
    await expectArrival("Lập lịch trình", `/plans/${sessionId}`);
    // From My Plans, the draft opens the same workspace.
    await page.goto("/plans?tab=drafts");
    await follow(/^Tiếp tục/);
    await expectArrival("Lập lịch trình", `/plans/${sessionId}`);
    await follow("Xem lượt chạy");
    await expectArrival("Lượt lập lịch với AI", `/plans/${sessionId}/agent`);

    const place = PLACES.postOffice.name;
    const control = (action: string) =>
      page.getByRole("button", { name: `${action} ${place}` });
    await control("Ghim").focus();
    await page.keyboard.press("Enter");
    await expect(control("Ghim")).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByText("Đã ghim (1)")).toBeVisible();
    await expect(control("Ghim")).toBeFocused();

    await page.keyboard.press("Tab");
    await expect(control("Loại")).toBeFocused();
    await page.keyboard.press("Space");
    await expect(page.getByText("Đã loại (1)")).toBeVisible();
    await expect(control("Khôi phục")).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.getByText("Đã loại (0)")).toBeHidden();
    await expect(control("Loại")).toBeFocused();

    await page.keyboard.press("Tab");
    await expect(control("Chi tiết")).toBeFocused();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: place });
    await expect(dialog).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(control("Chi tiết")).toBeFocused();
  });

  test("T12.9-AC-04: progress is announced, waits are held still and adoption and warnings are explained", async () => {
    const date = nextHoliday();
    const { page, sessionId } = await openPlan(sessions, date);
    await queueModelTurns({ ...proposalTurn({ date }), hold: "proposal" });
    await findPlaces(page).click();
    await waitForHeldTurn("proposal");
    await page.goto(`/plans/${sessionId}/agent`);
    const progress = page.getByTestId("progress-announcer");

    await test.step("reduced motion stops the indeterminate animation", async () => {
      const bar = page.locator(".tm-progress-bar");
      const animation = () =>
        bar.evaluate((node) => getComputedStyle(node).animationName);
      expect(await animation()).not.toBe("none");
      await page.emulateMedia({ reducedMotion: "reduce" });
      expect(await animation()).toBe("none");
    });

    await releaseModelTurn("proposal");
    await expect(progress).toContainText("Chờ bạn xác nhận");

    await test.step("Confirm cannot be repeated while it is pending", async () => {
      await queueModelTurns(
        { ...closedDraft(date), hold: "building" },
        { ...closedDraft(date), hold: "repairing" },
        closedDraft(date),
      );
      let release = () => {};
      const answered = new Promise<void>((resolve) => (release = resolve));
      let sent = 0;
      await page.route("**/agent-runs/*/confirmation", async (route) => {
        sent += 1;
        await answered;
        await route.continue();
      });
      await confirmButton(page).click();
      const pending = page.getByRole("button", { name: "Đang xác nhận…" });
      await expect(pending).toHaveAttribute("aria-disabled", "true");
      await pending.click({ force: true });
      expect(sent).toBe(1);
      release();
      await expect(page.getByTestId("confirm-announcer")).toContainText(
        "Đã gửi xác nhận.",
      );
      expect(sent).toBe(1);
    });

    await test.step("each milestone reaches the live region", async () => {
      await waitForHeldTurn("building");
      await expect(progress).toContainText("Đang tạo lịch trình");
      await releaseModelTurn("building");
      await waitForHeldTurn("repairing");
      await expect(progress).toContainText("Đang điều chỉnh lịch");
      await releaseModelTurn("repairing");
      await expect(progress).toContainText("Đã chạm giới hạn lập lịch");
    });

    await test.step("adoption explains the replacement and returns focus", async () => {
      await expect(
        page.getByRole("heading", { level: 3, name: "Cảnh báo" }),
      ).toBeVisible();
      const trigger = page.locator("[data-adopt]");
      await trigger.focus();
      await page.keyboard.press("Enter");
      const dialog = page.getByRole("dialog", {
        name: "Thay bản nháp bằng kết quả này?",
      });
      await expect(dialog).toHaveAccessibleDescription(
        /Các điểm dừng trong bản nháp đang chỉnh sẽ được thay/,
      );
      await page.keyboard.press("Escape");
      await expect(dialog).toBeHidden();
      await expect(trigger).toBeFocused();

      await page.keyboard.press("Enter");
      await dialog
        .getByRole("button", { name: "Thay bằng kết quả này" })
        .click();
      await expect(dialog).toBeHidden();
      await page.goto(`/plans/${sessionId}`);
      await expect(
        reviewPanel(page).getByRole("heading", { name: /cảnh báo$/ }),
      ).toBeVisible();
    });
  });
});
