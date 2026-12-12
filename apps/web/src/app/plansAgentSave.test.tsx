import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { formatVnd } from "@/shared/i18n";
import {
  api,
  evaluationBody,
  linh,
  minh,
  personEstimate,
  plannerSession,
  plannerSessionId,
  problem,
  serveSession,
  stopUuid,
  violationBody,
  warningBody,
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import { scheduleDetail, serveSchedule } from "../../tests/support/schedules";
import { server } from "../../tests/support/server";

const museum = stopUuid(1);
const church = stopUuid(2);
const museumName = "Bảo tàng Lịch sử Thành phố Hồ Chí Minh";
const churchName = "Nhà thờ Đức Bà Sài Gòn";
const museumNameEn = "Museum of Vietnamese History - Ho Chi Minh City";
const churchNameEn = "Saigon Notre-Dame Cathedral Basilica";
const scheduleId = "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e";

const trip: PlannerSessionFixture = {
  mode: "agent",
  scope: "group",
  participants: [linh, minh],
  itinerary: {
    "2026-12-12": [
      {
        stopId: museum,
        placeId: "p002",
        startMinute: 540,
        endMinute: 600,
        selections: { [linh]: ["p002-m1"], [minh]: ["p002-m1"] },
      },
      {
        stopId: church,
        placeId: "p015",
        startMinute: 660,
        endMinute: 720,
        selections: { [linh]: ["p015-m2"] },
      },
    ],
  },
};

type Amounts = [number | null, number | null];

const cost = (participantId: string, totalVnd: number | null) => ({
  participantId,
  visitChargeVnd: totalVnd,
  addOnsVnd: 0,
  totalVnd,
});

/** Linh's and Minh's amounts at the museum and at the church. */
function evaluation(
  atMuseum: Amounts,
  atChurch: Amounts,
  overrides: Record<string, unknown> = {},
) {
  const person = (id: string, index: 0 | 1) =>
    personEstimate({
      id,
      estimateVnd: (atMuseum[index] ?? 0) + (atChurch[index] ?? 0),
      complete: atMuseum[index] !== null && atChurch[index] !== null,
    });
  return evaluationBody({
    inputRevision: 1,
    draftRevision: 1,
    budget: { kind: "group", amountVnd: 3000000 },
    participants: [person(linh, 0), person(minh, 1)],
    stops: [
      {
        stopId: museum,
        costs: [cost(linh, atMuseum[0]), cost(minh, atMuseum[1])],
      },
      {
        stopId: church,
        costs: [cost(linh, atChurch[0]), cost(minh, atChurch[1])],
      },
    ],
    ...overrides,
  });
}

function serveWorkspace(
  shown: Record<string, unknown> | null,
  fixture: PlannerSessionFixture = trip,
) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json({
        ...plannerSession(fixture),
        evaluation: shown,
        ...(shown === null ? { evaluationStatus: "unavailable" } : {}),
      }),
    ),
  );
}

/** Records each Save and answers with the next response. */
function serveSaves(...responses: (() => Response)[]) {
  const saves: { key: string; body: Record<string, unknown> }[] = [];
  server.use(
    http.post(`${api}/schedules`, async ({ request }) => {
      saves.push({
        key: request.headers.get("Idempotency-Key") ?? "",
        body: (await request.json()) as Record<string, unknown>,
      });
      return responses[saves.length - 1]!();
    }),
  );
  return saves;
}

function renderPlanner(locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[`/plans/${plannerSessionId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

function card(stopId: string) {
  const found = document.querySelector<HTMLElement>(
    `li[data-stop-id="${stopId}"]`,
  );
  if (!found) throw new Error(`No card for stop ${stopId}`);
  return found;
}

/** The text of each traveler's amount on one stop card. */
function amounts(
  stopId: string,
  place: string,
  label = "Chi phí theo người tại",
) {
  return within(
    within(card(stopId)).getByRole("list", { name: `${label} ${place}` }),
  )
    .getAllByRole("listitem")
    .map((item) => item.textContent);
}

const vnd = (amount: number, locale: "vi" | "en" = "vi") =>
  formatVnd(amount, locale);
const panel = () =>
  screen.findByRole("region", { name: "Chi phí và kiểm tra" });
const saveButton = () =>
  within(screen.getByRole("region", { name: "Chi phí và kiểm tra" })).getByRole(
    "button",
    { name: "Lưu lịch trình" },
  );
const dialogNamed = (name: string) => screen.findByRole("dialog", { name });
const review = () => dialogNamed("Xem lại và lưu lịch trình");

beforeEach(() => {
  serveSession("member");
});

describe("Agent draft amounts", () => {
  it("shows each traveler's evaluated amount at each stop", async () => {
    // 70,000 admission with two 15,000 add-ons is the server's 100,000.
    const flagged = evaluation([100000, 70000], [0, 0]);
    flagged.participants[1]!.exceedsApplicableCap = true;
    serveWorkspace(flagged);
    const first = renderPlanner();
    const region = await panel();
    expect(amounts(museum, museumName)).toEqual([
      `Linh${vnd(100000)}`,
      `Minh${vnd(70000)}`,
    ]);
    expect(amounts(church, churchName)).toEqual([
      `Linh${vnd(0)}`,
      `Minh${vnd(0)}`,
    ]);
    expect(
      within(region).getByText("vượt mức chi tiêu cá nhân áp dụng"),
    ).toBeVisible();
    expect(region).not.toHaveTextContent(/trưởng nhóm|đặt mức/i);
    first.unmount();

    // Manual Mode and unavailable checks show no amounts on the stops.
    serveWorkspace(flagged, { ...trip, mode: "manual" });
    const manual = renderPlanner();
    await panel();
    expect(
      screen.queryByRole("list", { name: /^Chi phí theo người tại/ }),
    ).not.toBeInTheDocument();
    manual.unmount();
    serveWorkspace(null);
    renderPlanner();
    await panel();
    expect(
      screen.queryByRole("list", { name: /^Chi phí theo người tại/ }),
    ).not.toBeInTheDocument();
  });

  it("formats the amounts in English", async () => {
    serveWorkspace(evaluation([100000, 70000], [0, null]));
    renderPlanner("en");
    await screen.findByRole("region", { name: "Spending and checks" });
    expect(amounts(church, churchNameEn, "Cost per traveler at")).toEqual([
      `Linh${vnd(0, "en")}`,
      "MinhUnknown",
    ]);
    expect(amounts(museum, museumNameEn, "Cost per traveler at")[0]).toBe(
      `Linh${vnd(100000, "en")}`,
    );
  });

  it("marks an unknown amount and links the incomplete traveler to it", async () => {
    const violations = [
      violationBody("admissionMissing", "Minh chưa chọn vé vào cửa.", {
        stopId: church,
        participantId: minh,
      }),
      violationBody("freeEntryMissing", "Minh chưa chọn mục miễn phí.", {
        stopId: church,
        participantId: minh,
      }),
      violationBody("visitChargeUnresolved", "Chưa xác định được phí.", {
        stopId: museum,
        participantId: linh,
      }),
    ];
    serveWorkspace(
      evaluation([60000, 60000], [5000, null], {
        violations,
        saveable: false,
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    const region = await panel();
    expect(amounts(church, churchName)).toEqual([
      `Linh${vnd(5000)}`,
      "MinhChưa rõ",
    ]);
    for (const item of violations) {
      expect(within(region).getByText(item.message)).toBeVisible();
    }
    expect(saveButton()).toBeDisabled();

    const link = within(region).getByRole("button", {
      name: `Xem khoản chưa rõ tại ${churchName}`,
    });
    expect(link.closest("li")).toHaveTextContent("chưa tính đủ chi phí");
    expect(link.closest("li")).toHaveTextContent("Minh");
    await user.click(link);
    expect(card(church)).toHaveFocus();
  });
});

describe("Agent draft Save", () => {
  const before = () => evaluation([100000, 70000], [5000, 0]);
  const after = () =>
    evaluation([110000, 70000], [5000, 0], { estimateDigest: "e1.revised" });
  const created = () =>
    HttpResponse.json(scheduleDetail({ scheduleId }), { status: 201 });

  it("reviews a changed price and saves once after a lost response", async () => {
    serveWorkspace(before());
    const saves = serveSaves(
      () => HttpResponse.error(),
      () => problem("estimate-changed", 409, { evaluation: after() }),
      created,
    );
    serveSchedule(scheduleDetail({ scheduleId }));
    const user = userEvent.setup();
    renderPlanner();
    await panel();
    await user.click(saveButton());
    await review();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(saveButton()).toHaveFocus());

    await user.click(saveButton());
    const dialog = await review();
    expect(dialog.textContent).toContain(vnd(105000));
    expect(dialog.textContent).toContain(vnd(70000));
    // The dialog cannot send the creator to a stop behind it.
    expect(
      within(dialog).queryByRole("button", { name: /khoản chưa rõ/ }),
    ).not.toBeInTheDocument();
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu lịch trình" }),
    );
    await user.click(
      await within(dialog).findByRole("button", { name: "Thử lại" }),
    );
    const changed = await dialogNamed("Chi phí dự kiến đã thay đổi");
    expect(changed.textContent).toContain(vnd(115000));
    expect(saves[1]).toEqual(saves[0]);
    // The stop cards behind the dialog show the revised amounts too.
    expect(card(museum).textContent).toContain(`Linh${vnd(110000)}`);

    await user.click(
      within(changed).getByRole("button", { name: "Lưu với chi phí mới" }),
    );
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Lịch trình đã lưu",
      }),
    ).toBeVisible();
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(saves).toHaveLength(3);
    expect(new Set(saves.map((save) => save.key)).size).toBe(1);
    expect(saves[2]!.body.estimateDigest).toBe("e1.revised");
  });

  it("keeps the draft and links the stops of a rejected schedule", async () => {
    const warnings = [
      warningBody("rainForecast", "Dự báo có mưa vào buổi chiều.", {
        stopId: church,
      }),
    ];
    serveWorkspace({ ...before(), warnings });
    const violations = [
      violationBody("outsideOpeningHours", "Ngoài giờ mở cửa.", {
        stopId: museum,
      }),
      violationBody("travelGap", "Không đủ thời gian di chuyển.", {
        stopId: church,
      }),
    ];
    serveSaves(() =>
      problem("schedule-invalid", 422, {
        violations,
        evaluation: evaluation([100000, 70000], [null, 0], {
          violations,
          warnings,
          saveable: false,
        }),
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    const region = await panel();
    await user.click(saveButton());
    const dialog = await review();
    expect(dialog).toHaveTextContent("1 cảnh báo");
    expect(dialog).toHaveTextContent("Dự báo có mưa vào buổi chiều.");
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu lịch trình" }),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    for (const item of violations) {
      expect(within(region).getByText(item.message)).toBeVisible();
    }
    expect(
      within(region).getByRole("button", {
        name: /^Đến điểm dừng.*Bảo tàng Lịch sử/,
      }),
    ).toBeVisible();
    // The draft stays, with the amounts of the rejecting evaluation.
    expect(amounts(church, churchName)).toEqual([
      "LinhChưa rõ",
      `Minh${vnd(0)}`,
    ]);
    expect(saveButton()).toBeDisabled();
  });

  it("shows a closed session and stays on the workspace", async () => {
    serveWorkspace(before());
    serveSaves(() =>
      problem("planning-session-closed", 409, {
        state: "cancelled",
        scheduleId: null,
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await panel();
    expect(amounts(museum, museumName)).toHaveLength(2);
    await user.click(saveButton());
    await user.click(
      within(await review()).getByRole("button", { name: "Lưu lịch trình" }),
    );
    expect(
      await screen.findByRole("heading", { name: "Bản nháp này đã đóng" }),
    ).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 1, name: "Lập lịch trình" }),
    ).toBeVisible();
  });
});
