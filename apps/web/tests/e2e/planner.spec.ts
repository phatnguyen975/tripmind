import { expect, test, type Page } from "@playwright/test";
import { mockAllowance } from "../support/agentAllowance.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import {
  an,
  draft,
  linh,
  minh,
  mockPlaceDetails,
  mockPlacePicker,
  mockPlanner,
  mockSession,
  plannerSession,
  plannerSessionId,
} from "./support/planMocks.js";

const session = plannerSession({
  itinerary: {
    "2026-12-12": [
      {
        stopId: "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
        placeId: "p001",
        startMinute: 540,
        endMinute: 630,
      },
      {
        stopId: "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46",
        placeId: "p002",
        startMinute: 660,
        endMinute: 750,
      },
    ],
    // A date no longer in the trip keeps its stop in a dashed card.
    "2026-12-14": [
      {
        stopId: "9e1f3b5d-7a9c-4b2d-8e0f-6a8c0e2f4b68",
        placeId: "p015",
        startMinute: 600,
        endMinute: 630,
      },
    ],
  },
});

// A group trip whose p002 stop has an unresolved option chosen for An.
const optionsSession = plannerSession({
  scope: "group",
  itinerary: {
    "2026-12-12": [
      {
        stopId: "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46",
        placeId: "p002",
        startMinute: 660,
        endMinute: 750,
        selections: { [an]: ["p002-m3"] },
      },
    ],
  },
});

// An was suspended after being selected, so An can only be deselected.
const groupSession = plannerSession({ scope: "group", unavailable: [an] });

const plannerPath = `/plans/${plannerSessionId}`;

test.describe("Planner", () => {
  test("focuses the heading after Resume and describes the page", async ({
    page,
  }) => {
    await mockPlanner(page, {
      drafts: [draft(1, { sessionId: plannerSessionId })],
    });
    await mockSession(page, session);
    await page.goto("/plans");
    await page.getByRole("link", { name: /^Tiếp tục/ }).click();
    await expect(
      page.getByRole("heading", { name: "Lập lịch trình", level: 1 }),
    ).toBeFocused();
    await expect(page).toHaveTitle("Lập lịch trình · TripMind");
  });

  test("stores a start time typed with the keyboard with exactly one write", async ({
    page,
  }) => {
    await mockPlanner(page);
    const { drafts } = await mockSession(page, session);
    await page.goto(plannerPath);
    const start = page.getByLabel("Giờ bắt đầu").first();
    await expect(start).toHaveValue("09:00");
    await start.focus();
    // Each typed segment changes the field's value; leaving the field
    // commits once, and the controls stay disabled until the write ends.
    await page.keyboard.type("0930");
    // Tab first walks the field's own segments, such as AM/PM. Focus comes
    // back to the field after the write, so stop once a draft is sent.
    for (let step = 0; step < 5 && drafts.length === 0; step++) {
      await page.keyboard.press("Tab");
      await page.waitForTimeout(100);
    }

    await expect(page.getByText("Đã lưu bản nháp lúc 10:05")).toBeVisible();
    await expect(start).toBeEnabled();
    await expect(start).toHaveValue("09:30");
    await expect(start).toBeFocused();
    expect(drafts).toHaveLength(1);
    expect(drafts[0]!.itinerary[0]!.stops[0]).toMatchObject({
      startMinute: 570,
      endMinute: 660,
    });
  });

  test("uses one column below 1024 CSS px and two regions from 1024 px without overflow", async ({
    page,
  }) => {
    await mockPlanner(page);
    await mockSession(page, session);
    await page.goto(plannerPath);
    const itinerary = page.getByTestId("planner-itinerary");
    await expect(itinerary.getByRole("listitem")).toHaveCount(3);
    for (const width of [320, 390, 767, 768, 1024, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await expectNoOverflow(page);
      const column = await itinerary.boundingBox();
      const grid = await itinerary.locator("xpath=..").boundingBox();
      // The spending and checks region takes the other two fifths.
      expect(
        column!.width < grid!.width * 0.7,
        `two regions at ${width}px`,
      ).toBe(width >= 1024);
    }
  });

  test("adds a stop with the keyboard alone", async ({ page }) => {
    await mockPlanner(page);
    await mockPlacePicker(page);
    const { drafts } = await mockSession(page, session);
    await page.goto(plannerPath);
    const day = page.getByRole("region", { name: /13\/12/ });
    const add = day.getByRole("button", { name: "Thêm điểm dừng" });
    await add.focus();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Chọn địa điểm" });
    const search = dialog.getByRole("searchbox", { name: "Tìm địa điểm" });
    await expect(search).toBeFocused();
    await page.keyboard.type("ben");
    await expect(dialog.getByRole("status")).toHaveText("2 địa điểm");
    await page.keyboard.press("Tab");
    await expect(
      dialog.getByRole("button", { name: /Chợ Bến Thành/ }),
    ).toBeFocused();
    await page.keyboard.press("Enter");

    await expect(dialog).toBeHidden();
    await expect(
      day.getByRole("heading", { name: /Chợ Bến Thành/ }),
    ).toBeVisible();
    await expect(add).toBeFocused();
    expect(drafts).toHaveLength(1);
    expect(drafts[0]!.itinerary.at(-2)).toEqual({
      date: "2026-12-13",
      stops: [
        { placeId: "p079", startMinute: 480, endMinute: 570, selections: [] },
      ],
    });
  });

  test("reorders a stop and moves it to another day with the keyboard alone", async ({
    page,
  }) => {
    await mockPlanner(page);
    const { drafts } = await mockSession(page, session);
    await page.goto(plannerPath);
    const history = "Bảo tàng Lịch sử Thành phố Hồ Chí Minh";
    const moveUp = page.getByRole("button", { name: `Chuyển ${history} lên` });
    await moveUp.focus();
    await page.keyboard.press("Enter");
    const moveDown = page.getByRole("button", {
      name: `Chuyển ${history} xuống`,
    });
    // p002 is now first, so focus moves to its Down.
    await expect(moveDown).toBeFocused();
    expect(drafts).toHaveLength(1);
    expect(drafts[0]!.itinerary[0]!.stops.map((stop) => stop.placeId)).toEqual([
      "p002",
      "p001",
    ]);

    await page.keyboard.press("Tab");
    const dec12 = page.getByRole("region", { name: /12\/12/ });
    await expect(
      dec12.getByRole("button", { name: "Chuyển sang ngày" }).first(),
    ).toBeFocused();
    await page.keyboard.press("Enter");
    const menu = page.getByRole("menu");
    await expect(
      menu.getByRole("menuitem", { name: "Chủ Nhật 13/12" }),
    ).toBeFocused();
    await page.keyboard.press("Enter");

    const dec13 = page.getByRole("region", { name: /13\/12/ });
    await expect(
      dec13.getByRole("heading", { name: new RegExp(history) }),
    ).toBeVisible();
    await expect(
      dec13.getByRole("button", { name: "Chuyển sang ngày" }),
    ).toBeFocused();
    expect(drafts).toHaveLength(2);
    expect(drafts[1]!.itinerary[1]).toEqual({
      date: "2026-12-13",
      stops: [
        {
          stopId: "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46",
          placeId: "p002",
          startMinute: 660,
          endMinute: 750,
          selections: [],
        },
      ],
    });
  });

  test("reorders stops within a date by dragging the handle", async ({
    page,
  }) => {
    const [s1, s2, s3] = [
      "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24",
      "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46",
      "9e1f3b5d-7a9c-4b2d-8e0f-6a8c0e2f4b68",
    ];
    await mockPlanner(page);
    const { drafts } = await mockSession(
      page,
      plannerSession({
        itinerary: {
          "2026-12-12": [
            { stopId: s1, placeId: "p001", startMinute: 540, endMinute: 630 },
            { stopId: s2, placeId: "p002", startMinute: 660, endMinute: 750 },
            { stopId: s3, placeId: "p015", startMinute: 780, endMinute: 810 },
          ],
        },
      }),
    );
    await page.goto(plannerPath);
    const card = (stopId: string) =>
      page.locator(`li[data-stop-id="${stopId}"]`);
    const handle = (stopId: string) =>
      card(stopId).locator("[data-drag-handle]");
    // The third stop is dropped onto the first, so it moves ahead of both;
    // a swap would leave p002 last.
    // Both ends of the drag must be in the viewport.
    await page.setViewportSize({ width: 1280, height: 1600 });
    await card(s1).scrollIntoViewIfNeeded();
    const from = (await handle(s3).boundingBox())!;
    const to = (await card(s1).boundingBox())!;
    await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
    await page.mouse.down();
    await page.mouse.move(from.x + from.width / 2, from.y - 10, { steps: 5 });
    await page.mouse.move(from.x + from.width / 2, to.y + 10, { steps: 20 });
    await page.mouse.up();

    await expect.poll(() => drafts.length).toBe(1);
    expect(drafts[0]!.itinerary[0]!.stops).toEqual([
      expect.objectContaining({ stopId: s3, startMinute: 780 }),
      expect.objectContaining({ stopId: s1, startMinute: 540 }),
      expect.objectContaining({ stopId: s2, startMinute: 660 }),
    ]);
    await expect(
      card(s3).getByRole("button", { name: "Đổi địa điểm" }),
    ).toBeFocused();
  });

  test("chooses a priced option with the keyboard alone", async ({ page }) => {
    await mockPlanner(page);
    await mockPlaceDetails(page);
    const { drafts } = await mockSession(page, session);
    await page.goto(plannerPath);
    const stop = page.locator(
      'li[data-stop-id="8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46"]',
    );
    const summary = stop.getByText("Lựa chọn (0)");
    await summary.focus();
    await page.keyboard.press("Enter");
    const adult = stop
      .getByRole("group", { name: "Áp dụng cho: Vé tham quan (người lớn)" })
      .getByRole("checkbox", { name: "Linh" });
    await expect(adult).toBeVisible();
    await page.keyboard.press("Tab");
    await expect(adult).toBeFocused();
    await page.keyboard.press("Space");

    await expect(stop.getByText("Lựa chọn (1)")).toBeVisible();
    await expect(adult).toBeChecked();
    await expect(adult).toBeFocused();
    expect(drafts).toHaveLength(1);
    expect(drafts[0]!.itinerary[0]!.stops[1]!.selections).toEqual([
      {
        participantId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
        optionIds: ["p002-m1"],
      },
    ]);
  });

  test("updates the participants with the keyboard alone", async ({ page }) => {
    await mockPlanner(page);
    const { participantChanges } = await mockSession(page, groupSession);
    await page.goto(plannerPath);
    const participants = page.getByRole("group", { name: "Người tham gia" });
    const minhBox = participants.getByRole("checkbox", { name: "Minh" });
    await expect(minhBox).toBeChecked();
    await participants
      .getByRole("checkbox", { name: "Linh · Trưởng nhóm" })
      .focus();
    await page.keyboard.press("Tab");
    await expect(minhBox).toBeFocused();
    await page.keyboard.press("Space");
    await expect(minhBox).not.toBeChecked();
    // An's box comes next: still checked and enabled until An is removed.
    await page.keyboard.press("Tab");
    await page.keyboard.press("Space");
    await page.keyboard.press("Tab");
    const update = page.getByRole("button", {
      name: "Cập nhật người tham gia",
    });
    await expect(update).toBeFocused();
    let stored = page.waitForResponse(
      (response) => response.request().method() === "PATCH",
    );
    await page.keyboard.press("Enter");
    await stored;

    await expect(
      participants.getByRole("checkbox", { name: "An · không khả dụng" }),
    ).toBeDisabled();
    await expect(update).toBeFocused();
    expect(participantChanges).toEqual([
      { inputRevision: 1, participantIds: [linh] },
    ]);
    await page.keyboard.press("Shift+Tab");
    await expect(minhBox).toBeFocused();
    await page.keyboard.press("Space");
    await page.keyboard.press("Tab");
    stored = page.waitForResponse(
      (response) => response.request().method() === "PATCH",
    );
    await page.keyboard.press("Enter");
    await stored;
    await expect(update).toBeEnabled();
    await expect(minhBox).toBeChecked();
    await expect(update).toBeFocused();
    expect(participantChanges).toEqual([
      { inputRevision: 1, participantIds: [linh] },
      { inputRevision: 2, participantIds: [linh, minh] },
    ]);
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`has no axe violations with the place picker open in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockPlacePicker(page);
      await mockSession(page, session);
      await page.goto(plannerPath);
      await page
        .getByRole("region", { name: /13\/12/ })
        .getByRole("button", {
          name: locale === "vi" ? "Thêm điểm dừng" : "Add a stop",
        })
        .click();
      const dialog = page.getByRole("dialog");
      await expect(dialog.getByRole("listitem")).toHaveCount(2);
      await expectNoSeriousViolations(page);
      for (const width of [320, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        await expectNoOverflow(page);
      }
    });

    test(`has no axe violations with an options panel open in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockPlaceDetails(page);
      await mockSession(page, optionsSession);
      await page.goto(plannerPath);
      await page
        .getByText(locale === "vi" ? "Lựa chọn (1)" : "Options (1)")
        .click();
      const stop = page.locator(
        'li[data-stop-id="8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46"]',
      );
      await expect(
        stop.getByRole("checkbox", { name: "An", exact: true }),
      ).toHaveCount(3);
      await expectNoSeriousViolations(page);
      for (const width of [320, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        await expectNoOverflow(page);
      }
    });

    test(`has no axe violations with Move to day open in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSession(page, session);
      await page.goto(plannerPath);
      await page
        .getByRole("button", {
          name: locale === "vi" ? "Chuyển sang ngày" : "Move to day",
        })
        .first()
        .click();
      await expect(page.getByRole("menuitem")).toHaveCount(1);
      await expectNoSeriousViolations(page);
    });

    test(`has no axe violations for a group trip in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSession(page, groupSession);
      await page.goto(plannerPath);
      const participants = page.getByRole("group", {
        name: locale === "vi" ? "Người tham gia" : "Participants",
      });
      await expect(participants.getByRole("checkbox")).toHaveCount(3);
      await expectNoSeriousViolations(page);
      // The required-selection error below the group.
      for (const box of await participants.getByRole("checkbox").all()) {
        if (await box.isChecked()) await box.uncheck();
      }
      await participants.getByRole("button").click();
      await expect(participants.getByRole("alert")).toBeVisible();
      await expectNoSeriousViolations(page);
    });

    test(`has no axe violations in ${locale} ${theme}, including Edit details`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockSession(page, session);
      await page.goto(plannerPath);
      // The spending and checks panel has list items of its own.
      await expect(
        page.getByTestId("planner-itinerary").getByRole("listitem"),
      ).toHaveCount(3);
      await expectNoSeriousViolations(page);
      await page
        .getByRole("button", {
          name: locale === "vi" ? "Sửa thông tin" : "Edit details",
        })
        .click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await expectNoSeriousViolations(page);
    });
  }
});

const agentRunId = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";

/** An Agent session with the stops of `session`, and its run operations. */
async function mockAgentWorkspace(page: Page, currentRunId?: string) {
  await mockPlanner(page);
  await mockAllowance(page);
  await mockSession(page, {
    ...session,
    mode: "agent",
    ...(currentRunId === undefined ? {} : { currentRunId }),
  });
  const run = (locale: string) => ({
    runId: agentRunId,
    inputRevision: 1,
    progressRevision: 4,
    state: currentRunId === undefined ? "queued" : "limited",
    phase: "repair",
    milestone: currentRunId === undefined ? "queued" : "finished",
    proposalAvailable: false,
    resultAvailable: false,
    actions: {
      editSelection: false,
      confirmSelection: false,
      adoptResult: false,
    },
    selectionRevision: null,
    outcome:
      currentRunId === undefined
        ? null
        : {
            code: "toolLimit",
            message:
              locale === "en"
                ? "The run reached its tool limit."
                : "Lượt chạy đã chạm giới hạn công cụ.",
            severity: "error",
          },
  });
  await page.route(/\/agent-runs(\/[0-9a-f-]{36})?$/, (route) =>
    route.fulfill({
      status: route.request().method() === "POST" ? 202 : 200,
      json: run(route.request().headers()["accept-language"] ?? "vi"),
    }),
  );
}

test.describe("Agent panel", () => {
  test("starts from the keyboard and keeps focus on Start", async ({
    page,
  }) => {
    await mockAgentWorkspace(page);
    await page.goto(plannerPath);
    const panel = page.getByRole("region", { name: "Trợ lý lập lịch" });
    const start = panel.getByRole("button", { name: "Tìm địa điểm" });
    // Start is held until the allowance is read.
    await expect(panel.getByText("Còn lượt")).toBeVisible();
    await expect(start).toBeVisible();
    for (let step = 0; step < 40; step++) {
      if (await start.evaluate((node) => node === document.activeElement)) {
        break;
      }
      await page.keyboard.press("Tab");
    }
    await expect(start).toBeFocused();
    await page.keyboard.press("Enter");

    await expect(page.getByTestId("agent-announcer")).toHaveText(
      "Đã bắt đầu lượt mới. Đang chờ xử lý",
    );
    await expect(
      panel.getByRole("button", { name: "Tìm đề xuất mới" }),
    ).toBeFocused();
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    for (const [state, currentRunId] of [
      ["without a run", undefined],
      ["with a stopped run", agentRunId],
    ] as const) {
      test(`fits every width without axe violations ${state} in ${locale} ${theme}`, async ({
        page,
      }) => {
        await setPreferences(page, locale, theme);
        await mockAgentWorkspace(page, currentRunId);
        await page.goto(plannerPath);
        const panel = page.getByRole("region", {
          name: locale === "vi" ? "Trợ lý lập lịch" : "Itinerary assistant",
        });
        // Start, beside the allowance refresh button.
        const start = panel.getByRole("button", {
          name:
            locale === "vi"
              ? currentRunId
                ? "Tìm đề xuất mới"
                : "Tìm địa điểm"
              : currentRunId
                ? "Find a new proposal"
                : "Find places",
        });
        await expect(start).toBeVisible();
        if (currentRunId) {
          await expect(panel.getByRole("alert")).toBeVisible();
        }
        // A stopped run, like no run, leaves Start available.
        await expect(start).toBeEnabled();
        await expectNoSeriousViolations(page);
        for (const width of [320, 390, 767, 768, 1023, 1024, 1440]) {
          await page.setViewportSize({ width, height: 900 });
          await expect(panel).toBeVisible();
          await expectNoOverflow(page);
        }
      });
    }
  }
});

test.describe("Agent run route", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    for (const [state, currentRunId] of [
      ["without a run", undefined],
      ["with a stopped run", agentRunId],
    ] as const) {
      test(`fits narrow and wide widths without axe violations ${state} in ${locale} ${theme}`, async ({
        page,
      }) => {
        await setPreferences(page, locale, theme);
        await mockAgentWorkspace(page, currentRunId);
        await page.goto(`${plannerPath}/agent`);
        await expect(
          page.getByRole("heading", {
            level: 1,
            name: locale === "vi" ? "Lượt lập lịch với AI" : "Assistant run",
          }),
        ).toBeVisible();
        const back = page.getByRole("link", {
          name: locale === "vi" ? "Về kế hoạch" : "Back to planner",
        });
        await expect(back).toBeVisible();
        if (currentRunId) {
          await expect(page.getByRole("alert")).toBeVisible();
        }
        await expectNoSeriousViolations(page);
        for (const width of [320, 390, 767, 768, 1023, 1024, 1440]) {
          await page.setViewportSize({ width, height: 900 });
          await expect(back).toBeVisible();
          await expectNoOverflow(page);
        }
      });
    }
  }
});

test.describe("Agent draft quantities", () => {
  const stopId = "c0ffee00-0000-4000-8000-000000000001";

  /** A group stop where each traveler holds several of one add-on. */
  function quantitySession() {
    const body = plannerSession({
      mode: "agent",
      scope: "group",
      itinerary: {
        "2026-12-12": [
          {
            stopId,
            placeId: "p015",
            startMinute: 540,
            endMinute: 600,
            selections: { [linh]: ["p015-m2"], [minh]: ["p015-m2"] },
          },
        ],
      },
    });
    for (const selection of body.draft.itinerary[0]!.stops[0]!.selections) {
      Object.assign(selection.options[0]!, { quantity: 1000 });
    }
    return body;
  }

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`fits every width without axe violations with quantity controls in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockPlanner(page);
      await mockPlaceDetails(page);
      await mockSession(page, quantitySession());
      await page.goto(plannerPath);
      await page
        .getByText(locale === "vi" ? "Lựa chọn (2)" : "Options (2)")
        .click();
      const controls = page
        .locator(`li[data-stop-id="${stopId}"]`)
        .getByRole("spinbutton", {
          name: locale === "vi" ? /^Số lượng cho .*: / : /^Quantity for .*: /,
        });
      await expect(controls).toHaveCount(2);
      await expectNoSeriousViolations(page);
      for (const width of [320, 390, 767, 768, 1023, 1024, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        await expect(controls.first()).toBeVisible();
        await expectNoOverflow(page);
      }
    });
  }
});

test.describe("Agent review and Save", () => {
  const stopId = "c0ffee00-0000-4000-8000-000000000001";

  /** A group draft with an evaluated amount, or an unknown one, per person. */
  function reviewSession(unknown: boolean) {
    const body = plannerSession({
      mode: "agent",
      scope: "group",
      itinerary: {
        "2026-12-12": [
          {
            stopId,
            placeId: "p015",
            startMinute: 540,
            endMinute: 600,
            selections: { [linh]: ["p015-m2"], [minh]: ["p015-m2"] },
          },
        ],
      },
      violations: unknown
        ? [{ code: "admissionMissing", message: "Fixture", stopId }]
        : [],
    });
    const evaluation = body.evaluation!;
    const costs = evaluation.participants.map(({ participantId }, index) => ({
      participantId,
      visitChargeVnd: unknown && index === 1 ? null : 1000000,
      addOnsVnd: 0,
      totalVnd: unknown && index === 1 ? null : 1000000,
    }));
    Object.assign(evaluation, { stops: [{ stopId, costs }] });
    Object.assign(evaluation.participants[1]!, { complete: !unknown });
    return body;
  }

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    for (const unknown of [true, false]) {
      test(`fits every width without axe violations ${unknown ? "with an unknown amount" : "in the Save dialog"} in ${locale} ${theme}`, async ({
        page,
      }) => {
        await setPreferences(page, locale, theme);
        await mockPlanner(page);
        await mockSession(page, reviewSession(unknown));
        await page.goto(plannerPath);
        const review = page.getByRole("region", {
          name: locale === "vi" ? "Chi phí và kiểm tra" : "Spending and checks",
        });
        let shown = review;
        if (unknown) {
          await expect(
            review.getByRole("button", {
              name:
                locale === "vi"
                  ? /^Xem khoản chưa rõ tại/
                  : /^See the unknown cost at/,
            }),
          ).toBeVisible();
        } else {
          await review
            .getByRole("button", {
              name: locale === "vi" ? "Lưu lịch trình" : "Save schedule",
            })
            .click();
          shown = page.getByRole("dialog", {
            name:
              locale === "vi"
                ? "Xem lại và lưu lịch trình"
                : "Review and save the schedule",
          });
        }
        await expect(shown).toBeVisible();
        await expectNoSeriousViolations(page);
        for (const width of [320, 390, 767, 768, 1023, 1024, 1440]) {
          await page.setViewportSize({ width, height: 900 });
          await expect(shown).toBeVisible();
          await expectNoOverflow(page);
        }
      });
    }
  }
});
