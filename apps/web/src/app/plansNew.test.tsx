import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { useEffect } from "react";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  noBudgetGroup,
  problem,
  saigonWeekend,
  serveGroups,
  serveSession,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const sessionId = "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
const visited: string[] = [];

function LocationProbe() {
  const location = useLocation();
  useEffect(() => {
    visited.push(location.pathname);
  }, [location.pathname]);
  return null;
}

function renderNewPlan(path = "/plans/new", locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
        <LocationProbe />
      </AppProviders>
    </MemoryRouter>,
  );
}

function servePlaces() {
  server.use(
    http.get(`${api}/places`, () =>
      HttpResponse.json({
        release: { version: "hcm-r1" },
        items: [
          {
            id: "p017",
            nameVi: "Chợ Bến Thành",
            nameEn: "Ben Thanh Market",
            type: { code: "market", labelVi: "Chợ" },
            district: "Quận 1",
            priceLevel: 1,
            primaryImage: null,
          },
        ],
        nextCursor: null,
      }),
    ),
  );
}

/** Records each start request body and answers with the given response. */
function serveStart(
  respond: () => Response = () =>
    HttpResponse.json(
      { sessionId, state: "open", evaluationStatus: "available" },
      { status: 201 },
    ),
) {
  const bodies: unknown[] = [];
  server.use(
    http.post(`${api}/planning-sessions`, async ({ request }) => {
      bodies.push(await request.json());
      return respond();
    }),
  );
  return bodies;
}

async function choosePlace(user: ReturnType<typeof userEvent.setup>) {
  await user.type(
    screen.getByRole("combobox", { name: /Điểm xuất phát/ }),
    "ben",
  );
  await user.click(
    await screen.findByRole("option", { name: "Chợ Bến Thành" }),
  );
}

async function fillIndividual(user: ReturnType<typeof userEvent.setup>) {
  await screen.findByRole("radio", { name: "Một mình tôi" });
  fireEvent.change(screen.getByLabelText(/Ngày bắt đầu/), {
    target: { value: "2026-12-12" },
  });
  const days = screen.getByLabelText(/Số ngày/);
  await user.clear(days);
  await user.type(days, "2");
  await choosePlace(user);
  await user.type(screen.getByLabelText(/Ngân sách của bạn/), "1.000.000");
}

const startButton = () =>
  screen.getByRole("button", { name: "Bắt đầu lập lịch" });

beforeEach(() => {
  visited.length = 0;
  // 2026-12-07 10:00 in Ho Chi Minh City. Only Date is faked.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-07T03:00:00Z"));
  serveSession("member");
  serveGroups();
  servePlaces();
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllEnvs();
});

describe("New plan: individual trip", () => {
  it("starts an individual trip and opens the planner", async () => {
    const user = userEvent.setup();
    const bodies = serveStart();
    renderNewPlan();
    await fillIndividual(user);
    expect(screen.getByRole("radio", { name: "Một mình tôi" })).toBeChecked();
    expect(
      screen.getByRole("checkbox", { name: "Cùng khung giờ mọi ngày" }),
    ).toBeChecked();
    await user.click(startButton());
    await waitFor(() => expect(visited).toContain(`/plans/${sessionId}`));
    expect(bodies).toEqual([
      {
        scope: "individual",
        days: [
          { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
          { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
        ],
        startingPlaceId: "p017",
        individualBudgetVnd: 1000000,
      },
    ]);
  });

  it("summarizes invalid entries, marks them and focuses the first without a request", async () => {
    const user = userEvent.setup();
    const bodies = serveStart();
    renderNewPlan();
    await screen.findByRole("radio", { name: "Một mình tôi" });
    fireEvent.change(screen.getByLabelText(/Ngày bắt đầu/), {
      target: { value: "2026-12-06" },
    });
    await user.type(screen.getByLabelText(/Ngân sách của bạn/), "999");
    await user.click(startButton());
    const summary = await screen.findByRole("alert");
    expect(summary).toHaveTextContent("Hãy sửa 3 mục được đánh dấu.");
    expect(
      within(summary)
        .getAllByRole("link")
        .map((link) => link.getAttribute("href")),
    ).toEqual(["#start-date", "#starting-place", "#budget"]);
    expect(screen.getByLabelText(/Ngày bắt đầu/)).toHaveFocus();
    expect(screen.getByLabelText(/Ngày bắt đầu/)).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(screen.getByLabelText(/Ngày bắt đầu/)).toHaveAccessibleDescription(
      expect.stringContaining("Chọn ngày bắt đầu từ hôm nay đến 365 ngày tới."),
    );
    expect(
      screen.getByRole("combobox", { name: /Điểm xuất phát/ }),
    ).toHaveAttribute("aria-invalid", "true");
    expect(
      screen.getByLabelText(/Ngân sách của bạn/),
    ).toHaveAccessibleDescription(
      expect.stringContaining("Nhập số nguyên từ 1.000 đến 1.000.000.000 VND."),
    );
    expect(bodies).toEqual([]);
  });

  it("shows one fieldset per date with its own hours and rejects overlapping hours", async () => {
    const user = userEvent.setup();
    const bodies = serveStart();
    renderNewPlan();
    await fillIndividual(user);
    await user.click(
      screen.getByRole("checkbox", { name: "Cùng khung giờ mọi ngày" }),
    );
    const first = screen.getByRole("group", { name: /^Ngày 1/ });
    const second = screen.getByRole("group", { name: /^Ngày 2/ });
    fireEvent.change(within(first).getByLabelText("Bắt đầu lúc"), {
      target: { value: "18:00" },
    });
    fireEvent.change(within(first).getByLabelText(/Kết thúc lúc/), {
      target: { value: "03:00" },
    });
    await user.click(
      within(first).getByRole("checkbox", { name: "Kết thúc ngày hôm sau" }),
    );
    expect(first).toHaveTextContent("(+1 ngày)");
    fireEvent.change(within(second).getByLabelText("Bắt đầu lúc"), {
      target: { value: "02:00" },
    });
    await user.click(startButton());
    expect(
      await within(first).findByText(
        "Khung giờ này chồng lên khung giờ của ngày sau.",
      ),
    ).toBeVisible();
    expect(within(first).getByLabelText(/Kết thúc lúc/)).toHaveFocus();
    expect(bodies).toEqual([]);
  });

  it("sends an overnight window that ends the next day", async () => {
    const user = userEvent.setup();
    const bodies = serveStart();
    renderNewPlan();
    await fillIndividual(user);
    fireEvent.change(screen.getByLabelText("Bắt đầu lúc"), {
      target: { value: "18:00" },
    });
    fireEvent.change(screen.getByLabelText(/Kết thúc lúc/), {
      target: { value: "02:00" },
    });
    await user.click(
      screen.getByRole("checkbox", { name: "Kết thúc ngày hôm sau" }),
    );
    expect(screen.getByText("(+1 ngày)")).toBeVisible();
    await user.click(startButton());
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect((bodies[0] as { days: unknown }).days).toEqual([
      { date: "2026-12-12", opensAtMinute: 1080, closesAtMinute: 1560 },
      { date: "2026-12-13", opensAtMinute: 1080, closesAtMinute: 1560 },
    ]);
  });

  it("shows a server rejection of the starting point on its field", async () => {
    const user = userEvent.setup();
    serveStart(() =>
      problem("invalid-input", 422, {
        errors: [
          {
            pointer: "/startingPlaceId",
            code: "invalid",
            message: "Choose a place in the active release.",
          },
        ],
      }),
    );
    renderNewPlan();
    await fillIndividual(user);
    await user.click(startButton());
    const field = screen.getByRole("combobox", { name: /Điểm xuất phát/ });
    await waitFor(() => expect(field).toHaveAttribute("aria-invalid", "true"));
    expect(field).toHaveAccessibleDescription(
      expect.stringContaining("Địa điểm này không còn trong dữ liệu hiện tại."),
    );
    expect(field).toHaveFocus();
    expect(visited).not.toContain(`/plans/${sessionId}`);
  });

  it.each([
    [
      "the open-session limit",
      () => problem("open-session-limit", 409),
      "Bạn đang có 20 bản nháp. Hãy lưu hoặc huỷ bớt một bản để lập kế hoạch mới.",
    ],
    [
      "an unavailable release",
      () => problem("places-unavailable", 503),
      "Dữ liệu địa điểm tạm thời không khả dụng. Bạn vẫn xem được bản nháp và lịch trình đã lưu; hãy thử lại sau.",
    ],
    [
      "a server error",
      () => problem("internal-error", 500),
      "Không tạo được kế hoạch. Hãy xem danh sách bản nháp trước khi thử lại.",
    ],
  ])(
    "shows a notice for %s and keeps every entry",
    async (_name, respond, notice) => {
      const user = userEvent.setup();
      const bodies = serveStart(respond);
      renderNewPlan();
      await fillIndividual(user);
      await user.click(startButton());
      expect(await screen.findByRole("alert")).toHaveTextContent(notice);
      expect(bodies).toHaveLength(1);
      expect(screen.getByLabelText(/Ngày bắt đầu/)).toHaveValue("2026-12-12");
      expect(screen.getByLabelText(/Số ngày/)).toHaveValue(2);
      expect(
        screen.getByRole("combobox", { name: /Điểm xuất phát/ }),
      ).toHaveValue("Chợ Bến Thành");
      expect(screen.getByLabelText(/Ngân sách của bạn/)).toHaveValue(
        "1.000.000",
      );
      expect(visited).not.toContain(`/plans/${sessionId}`);
    },
  );

  it("links the open-session limit notice to the drafts in progress", async () => {
    const user = userEvent.setup();
    serveStart(() => problem("open-session-limit", 409));
    renderNewPlan();
    await fillIndividual(user);
    await user.click(startButton());
    const notice = await screen.findByRole("alert");
    expect(
      within(notice).getByRole("link", { name: "Xem bản nháp đang lập" }),
    ).toHaveAttribute("href", "/plans?tab=drafts");
  });

  it("uses the Ho Chi Minh City date as today just after local midnight", async () => {
    // 2026-12-08 00:30 in Ho Chi Minh City, in a browser far from UTC+7.
    vi.stubEnv("TZ", "America/Los_Angeles");
    vi.setSystemTime(new Date("2026-12-07T17:30:00Z"));
    expect(new Date().getTimezoneOffset()).not.toBe(-420);
    const user = userEvent.setup();
    const bodies = serveStart();
    renderNewPlan();
    await fillIndividual(user);
    fireEvent.change(screen.getByLabelText(/Ngày bắt đầu/), {
      target: { value: "2026-12-07" },
    });
    await user.click(startButton());
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Hãy sửa 1 mục được đánh dấu.",
    );
    fireEvent.change(screen.getByLabelText(/Ngày bắt đầu/), {
      target: { value: "2026-12-08" },
    });
    await user.click(startButton());
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(
      (bodies[0] as { days: { date: string }[] }).days.map((day) => day.date),
    ).toEqual(["2026-12-08", "2026-12-09"]);
  });
});

describe("New plan: group trip", () => {
  async function chooseGroupScope(user: ReturnType<typeof userEvent.setup>) {
    await user.click(await screen.findByRole("radio", { name: "Một nhóm" }));
  }

  it("shows each group's budget, hides the budget field and starts without a budget", async () => {
    const user = userEvent.setup();
    const bodies = serveStart();
    renderNewPlan();
    await chooseGroupScope(user);
    const groups = screen.getByRole("radiogroup", { name: "Nhóm" });
    expect(
      within(groups).getByRole("radio", { name: /Saigon Weekend/ }),
    ).toHaveAccessibleDescription(expect.stringContaining("3.000.000"));
    // Text matching normalizes the no-break space of the VND format.
    expect(groups).toHaveTextContent("Ngân sách nhóm 3.000.000 ₫");
    expect(groups).toHaveTextContent("Chưa có ngân sách nhóm");
    await user.click(startButton());
    expect(groups).toHaveAccessibleDescription(
      expect.stringContaining("Chọn một nhóm."),
    );
    expect(within(groups).getAllByRole("radio")[0]).toHaveFocus();
    expect(screen.queryByLabelText(/Ngân sách của bạn/)).toBeNull();
    await user.click(
      within(groups).getByRole("radio", { name: /Saigon Weekend/ }),
    );
    fireEvent.change(screen.getByLabelText(/Ngày bắt đầu/), {
      target: { value: "2026-12-12" },
    });
    await choosePlace(user);
    await user.click(startButton());
    await waitFor(() => expect(visited).toContain(`/plans/${sessionId}`));
    expect(bodies).toEqual([
      {
        scope: "group",
        groupId: saigonWeekend,
        days: [
          { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 },
        ],
        startingPlaceId: "p017",
      },
    ]);
  });

  it("asks the organizer to set a budget and keeps the entries", async () => {
    const user = userEvent.setup();
    serveStart(() => problem("group-budget-required", 409));
    renderNewPlan();
    await chooseGroupScope(user);
    await user.click(screen.getByRole("radio", { name: /Chưa có ngân sách/ }));
    fireEvent.change(screen.getByLabelText(/Ngày bắt đầu/), {
      target: { value: "2026-12-12" },
    });
    await choosePlace(user);
    await user.click(startButton());
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Nhóm này chưa có ngân sách. Hãy nhờ trưởng nhóm đặt ngân sách trước khi lập kế hoạch.",
    );
    expect(
      screen.getByRole("radio", { name: /Chưa có ngân sách/ }),
    ).toBeChecked();
    expect(screen.getByLabelText(/Ngày bắt đầu/)).toHaveValue("2026-12-12");
  });

  it("preselects the group in the address", async () => {
    renderNewPlan(`/plans/new?group=${saigonWeekend}`);
    expect(
      await screen.findByRole("radio", { name: /Saigon Weekend/ }),
    ).toBeChecked();
    expect(screen.getByRole("radio", { name: "Một nhóm" })).toBeChecked();
  });

  it("preselects nothing for a group outside the list", async () => {
    renderNewPlan("/plans/new?group=5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20");
    expect(
      await screen.findByRole("radio", { name: "Một mình tôi" }),
    ).toBeChecked();
    expect(screen.queryByRole("radio", { name: /Saigon Weekend/ })).toBeNull();
  });

  it("shows that a group is no longer available", async () => {
    const user = userEvent.setup();
    serveStart(() => problem("group-not-found", 404));
    renderNewPlan(`/plans/new?group=${noBudgetGroup}`);
    await screen.findByRole("radio", { name: /Chưa có ngân sách/ });
    fireEvent.change(screen.getByLabelText(/Ngày bắt đầu/), {
      target: { value: "2026-12-12" },
    });
    await choosePlace(user);
    await user.click(startButton());
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Nhóm này không còn khả dụng với bạn. Hãy chọn nhóm khác.",
    );
  });

  it("explains that a member without groups can join one", async () => {
    const user = userEvent.setup();
    serveGroups([]);
    renderNewPlan();
    await chooseGroupScope(user);
    expect(screen.getByText("Bạn chưa thuộc nhóm nào.")).toBeVisible();
    expect(screen.getByRole("link", { name: "Mở Nhóm" })).toHaveAttribute(
      "href",
      "/groups",
    );
    await user.click(startButton());
    const summary = await screen.findByRole("alert");
    expect(within(summary).getAllByRole("link")[0]).toHaveAttribute(
      "href",
      "#group",
    );
    const target = document.getElementById("group");
    expect(target).toHaveFocus();
    expect(target).toHaveTextContent("Chọn một nhóm.");
  });
});
