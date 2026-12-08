import { expect, test } from "@playwright/test";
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
      await expect(page.getByRole("listitem")).toHaveCount(3);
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
