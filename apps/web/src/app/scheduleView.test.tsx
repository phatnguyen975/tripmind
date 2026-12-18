import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  problem,
  serveSession,
  type Role,
} from "../../tests/support/plans";
import {
  blockPlaceRequests,
  cathedralStopId,
  linhId,
  minhId,
  scheduleDetail,
  serveSchedule,
} from "../../tests/support/schedules";
import { server } from "../../tests/support/server";

const scheduleId = "9d2f4b6a-1c3e-4a5b-8d7f-000000000001";

function renderSchedule(locale?: "en", path = `/schedules/${scheduleId}`) {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const main = () => within(screen.getByRole("main"));
// The heading exists while loading; it names the dates once the page loads.
const loaded = (dates: RegExp = /12 thg 12, 2026/) =>
  main().findByRole("heading", { level: 1, name: dates });
// A day's stops are its direct items; a stop's warnings are nested items.
const stopsOf = (day: HTMLElement) => Array.from(day.children) as HTMLElement[];
const section = (name: string) =>
  screen.getByRole("heading", { name }).closest("section")!;

describe("Saved schedule page", () => {
  it("shows the header with the dates, scope, saver and the read-only note", async () => {
    serveSession("member");
    serveSchedule(scheduleDetail());
    renderSchedule();
    const heading = await loaded();
    expect(heading).toHaveTextContent("12 thg 12, 2026 – 13 thg 12, 2026");
    const page = main().getByRole("link", { name: "Về Kế hoạch của tôi" });
    expect(page).toHaveAttribute("href", "/plans?tab=saved");
    expect(screen.getByText("Nhóm Saigon Weekend")).toBeVisible();
    expect(screen.getByText(/Lưu 10:10 7 thg 12, 2026 bởi Minh/)).toBeVisible();
    expect(screen.getByText("Lịch trình đã lưu chỉ để xem.")).toBeVisible();
    expect(document.title).toBe(
      "Lịch trình 12 thg 12, 2026 – 13 thg 12, 2026 · TripMind",
    );
  });

  it("shows the stops in date and visit order with times, places, selections and +1 day", async () => {
    serveSession("member");
    serveSchedule(scheduleDetail());
    renderSchedule();
    await loaded();
    expect(screen.getByText(/Xuất phát/)).toHaveTextContent("Chợ Bến Thành");
    const days = screen.getAllByRole("list", { name: /^Ngày \d/ });
    expect(days).toHaveLength(2);
    const [first, second] = days.map(stopsOf);
    expect(first).toHaveLength(2);
    expect(first![0]).toHaveTextContent("09:00–10:00");
    expect(first![0]).toHaveTextContent("Nhà thờ Đức Bà Sài Gòn");
    expect(first![0]).toHaveTextContent("Ngoài trời");
    expect(first![0]).toHaveTextContent(/Linh: Gửi xe máy \(5\.000\s?₫\)/);
    expect(first![1]).toHaveTextContent("11:00–12:00");
    expect(first![1]).toHaveTextContent("Bến Nhà Rồng");
    expect(first![1]).toHaveTextContent("Trong nhà");
    expect(second![0]).toHaveTextContent("23:30–00:30 (+1 ngày)");
    expect(second![0]).not.toHaveTextContent(/23:30 \(\+1/);
    expect(
      screen.getByRole("heading", { level: 3, name: /^Ngày 1 · /i }),
    ).toBeVisible();
  });

  it("names places in English with the Vietnamese name as fallback", async () => {
    serveSession("member");
    serveSchedule(scheduleDetail());
    renderSchedule("en");
    await loaded(/Dec 12, 2026/);
    const [first] = screen.getAllByRole("list", { name: /^Day \d/ });
    const [cathedral, wharf] = stopsOf(first!);
    expect(cathedral).toHaveTextContent("Saigon Notre-Dame Cathedral Basilica");
    expect(cathedral).toHaveTextContent("Outdoor");
    expect(wharf).toHaveTextContent("Bến Nhà Rồng");
    expect(screen.getByText(/23:30–00:30 \(\+1 day\)/)).toBeVisible();
    expect(document.title).toBe(
      "Schedule Dec 12, 2026 – Dec 13, 2026 · TripMind",
    );
  });

  it("shows each estimate, the total, the budget at Save and the release", async () => {
    serveSession("member");
    serveSchedule(scheduleDetail());
    renderSchedule();
    await loaded();
    const spending = section("Chi phí dự kiến");
    expect(within(spending).getByText("Linh").parentElement).toHaveTextContent(
      /15\.000\s?₫/,
    );
    expect(within(spending).getByText("Minh").parentElement).toHaveTextContent(
      /5\.000\s?₫/,
    );
    expect(spending).toHaveTextContent(/Tổng\s*20\.000\s?₫/);
    expect(spending).toHaveTextContent(/Ngân sách lúc lưu 3\.000\.000\s?₫/);
    expect(spending).toHaveTextContent("Dữ liệu hcm-r1");
  });

  it("shows a warning on its stop and in Saved warnings, including an unknown code", async () => {
    serveSession("member");
    serveSchedule(scheduleDetail());
    renderSchedule();
    await loaded();
    const warnings = section("Cảnh báo khi lưu");
    expect(
      within(warnings).getByText(
        "Giờ mở cửa ngày lễ chưa được xác minh cho điểm dừng này.",
      ),
    ).toBeVisible();
    expect(
      within(warnings).getByText("Một cảnh báo mới của máy chủ."),
    ).toBeVisible();
    const [first] = screen.getAllByRole("list", { name: /^Ngày \d/ });
    const cathedral = stopsOf(first!)[0]!;
    expect(cathedral).toHaveTextContent(
      "Giờ mở cửa ngày lễ chưa được xác minh cho điểm dừng này.",
    );
    // A warning without a stop is not repeated on any stop.
    expect(screen.getAllByText("Một cảnh báo mới của máy chủ.")).toHaveLength(
      1,
    );
    expect(cathedralStopId).toBeTruthy();
  });

  it("omits Saved warnings when there are none", async () => {
    serveSession("member");
    serveSchedule(scheduleDetail({ warnings: [] }));
    renderSchedule();
    await loaded();
    expect(
      screen.queryByRole("heading", { name: "Cảnh báo khi lưu" }),
    ).toBeNull();
  });

  it("requests the schedule again in the new language after a switch", async () => {
    serveSession("member");
    const languages: (string | null)[] = [];
    server.use(
      http.get(`${api}/schedules/:id`, ({ request }) => {
        languages.push(request.headers.get("Accept-Language"));
        return HttpResponse.json(scheduleDetail());
      }),
    );
    renderSchedule();
    await loaded();
    const user = userEvent.setup();
    await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
    await user.click(screen.getByRole("option", { name: "English" }));
    await waitFor(() => expect(languages).toEqual(["vi", "en"]));
    expect(
      await screen.findByRole("heading", { name: "Saved warnings" }),
    ).toBeVisible();
  });

  it("shows the not-found page with a link to the Saved tab on a 404", async () => {
    serveSession("member");
    server.use(
      http.get(`${api}/schedules/:id`, () =>
        problem("schedule-not-found", 404),
      ),
    );
    renderSchedule();
    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy lịch trình" }),
    ).toBeVisible();
    expect(
      screen.getByText("Lịch trình này không tồn tại hoặc bạn không xem được."),
    ).toBeVisible();
    const links = screen.getAllByRole("link", { name: "Về Kế hoạch của tôi" });
    for (const link of links) {
      expect(link).toHaveAttribute("href", "/plans?tab=saved");
    }
  });

  it("shows the ineligible page on a 403 and for a business session", async () => {
    serveSession("member");
    server.use(
      http.get(`${api}/schedules/:id`, () => problem("access-denied", 403)),
    );
    const denied = renderSchedule();
    await waitFor(() =>
      expect(
        screen.getByRole("heading", {
          name: "Tài khoản này không lập được kế hoạch",
        }),
      ).toBeVisible(),
    );
    denied.unmount();

    serveSession("business" satisfies Role);
    renderSchedule();
    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
  });

  it("asks a signed-out visitor to sign in without a schedule request", async () => {
    serveSession(null);
    let requested = false;
    server.use(
      http.get(`${api}/schedules/:id`, () => {
        requested = true;
        return HttpResponse.json(scheduleDetail());
      }),
    );
    renderSchedule();
    expect(
      await screen.findByRole("heading", {
        name: "Hãy đăng nhập để lập kế hoạch",
      }),
    ).toBeVisible();
    expect(requested).toBe(false);
  });

  it("returns to sign-in on a 401", async () => {
    serveSession("member");
    server.use(
      http.get(`${api}/schedules/:id`, () =>
        problem("invalid-access-token", 401),
      ),
    );
    renderSchedule();
    expect(
      await screen.findByRole("heading", { name: "Đăng nhập", level: 1 }),
    ).toBeVisible();
  });

  it("shows Try again on a 500 and loads after a successful retry", async () => {
    serveSession("member");
    let calls = 0;
    server.use(
      http.get(`${api}/schedules/:id`, () => {
        calls += 1;
        return calls === 1
          ? problem("internal-error", 500)
          : HttpResponse.json(scheduleDetail());
      }),
    );
    renderSchedule();
    await userEvent.click(
      await screen.findByRole("button", { name: "Thử lại" }),
    );
    expect(
      await main().findByRole("heading", {
        level: 1,
        name: /12 thg 12, 2026/,
      }),
    ).toBeVisible();
  });

  it("renders while place search is down and asks for no place", async () => {
    serveSession("member");
    serveSchedule(scheduleDetail());
    const placeRequests = blockPlaceRequests();
    renderSchedule();
    await loaded();
    expect(screen.getAllByRole("list", { name: /^Ngày \d/ })).toHaveLength(2);
    expect(placeRequests).toEqual([]);
  });

  describe("current budget status", () => {
    const anId = "b3d5f7a9-2c4e-4a6b-9d8f-1e3a5c7e9b11";
    const threePeople = [
      { participantId: linhId, displayName: "Linh", estimateVnd: 15000 },
      { participantId: minhId, displayName: "Minh", estimateVnd: 5000 },
      { participantId: anId, displayName: "An", estimateVnd: 0 },
    ];
    const status = (
      state: "withinLimits" | "overBudget",
      exceededLimits: string[],
      participantsOverCap: string[] = [],
      currentGroupBudgetVnd = 2500000,
    ) => ({
      state,
      currentGroupBudgetVnd,
      exceededLimits,
      participantsOverCap,
    });

    it("shows Over budget, the current budget and the group-budget statement, leaving accepted amounts unchanged", async () => {
      serveSession("member");
      serveSchedule(
        scheduleDetail({ budgetStatus: status("overBudget", ["groupBudget"]) }),
      );
      renderSchedule();
      await loaded();
      const card = section("Vượt ngân sách");
      expect(card).toHaveTextContent(/Ngân sách nhóm hiện tại 2\.500\.000\s?₫/);
      expect(card).toHaveTextContent(
        "Tổng chi phí vượt ngân sách nhóm hiện tại.",
      );
      expect(card).not.toHaveTextContent("vượt mức chi tiêu cá nhân");
      const spending = section("Chi phí dự kiến");
      expect(spending).toHaveTextContent(/Ngân sách lúc lưu 3\.000\.000\s?₫/);
      expect(spending).toHaveTextContent(/Tổng\s*20\.000\s?₫/);
      expect(spending).not.toHaveTextContent("vượt mức chi tiêu cá nhân");
    });

    it("names every participant over the applicable cap and flags each, with no cap amount or holder", async () => {
      serveSession("member");
      serveSchedule(
        scheduleDetail({
          participants: threePeople,
          budgetStatus: status(
            "overBudget",
            ["applicableCap"],
            [linhId, minhId, anId],
          ),
        }),
      );
      renderSchedule();
      await loaded();
      const card = section("Vượt ngân sách");
      expect(card).toHaveTextContent(
        "Linh, Minh, An vượt mức chi tiêu cá nhân áp dụng.",
      );
      expect(card).not.toHaveTextContent("vượt ngân sách nhóm hiện tại");
      const spending = section("Chi phí dự kiến");
      for (const name of ["Linh", "Minh", "An"]) {
        expect(
          within(spending).getByText(name).closest("li"),
        ).toHaveTextContent("vượt mức chi tiêu cá nhân áp dụng");
      }
      // Only budgets, estimates, the total and option prices are amounts.
      const amounts = (screen.getByRole("main").textContent ?? "").match(
        /\d[\d.]*\s?₫/g,
      );
      expect(new Set(amounts?.map((text) => text.replace(/\s/g, "")))).toEqual(
        new Set([
          "5.000₫",
          "15.000₫",
          "20.000₫",
          "0₫",
          "3.000.000₫",
          "2.500.000₫",
        ]),
      );
      expect(screen.getByRole("main").textContent).not.toMatch(
        /đặt bởi|người đặt|set by|holder/i,
      );
    });

    it("shows both statements when both limits are exceeded", async () => {
      serveSession("member");
      serveSchedule(
        scheduleDetail({
          participants: threePeople,
          budgetStatus: status(
            "overBudget",
            ["groupBudget", "applicableCap"],
            [minhId],
          ),
        }),
      );
      renderSchedule("en");
      await loaded(/Dec 12, 2026/);
      const card = section("Over budget");
      expect(card).toHaveTextContent(
        "The total is above the current group budget.",
      );
      expect(card).toHaveTextContent("Minh over the applicable personal cap.");
    });

    it("shows Within limits with no exceeded-limit text and still totals every estimate", async () => {
      serveSession("member");
      serveSchedule(
        scheduleDetail({
          participants: threePeople,
          budgetStatus: status("withinLimits", [], [], 3000000),
        }),
      );
      renderSchedule();
      await loaded();
      const card = section("Trong giới hạn");
      expect(card).toHaveTextContent(/Ngân sách nhóm hiện tại 3\.000\.000\s?₫/);
      expect(card).not.toHaveTextContent(/vượt/);
      expect(section("Chi phí dự kiến")).toHaveTextContent(
        /Tổng\s*20\.000\s?₫/,
      );
      expect(
        screen.queryByRole("heading", { name: "Vượt ngân sách" }),
      ).toBeNull();
    });

    it("has no status card for an individual schedule", async () => {
      serveSession("member");
      serveSchedule(
        scheduleDetail({
          scope: "individual",
          group: null,
          budgetStatus: null,
        }),
      );
      renderSchedule();
      await loaded();
      expect(
        screen.queryByRole("heading", { name: "Trong giới hạn" }),
      ).toBeNull();
      expect(
        screen.queryByRole("heading", { name: "Vượt ngân sách" }),
      ).toBeNull();
      expect(screen.queryByText(/Ngân sách nhóm hiện tại/)).toBeNull();
    });
  });

  describe("Shared edit entry and Saved filter return", () => {
    it("shows Edit itinerary link when sharedEdit.state is editable", async () => {
      serveSession("member");
      serveSchedule({
        ...scheduleDetail(),
        revision: 4,
        mode: "manual",
        sharedEdit: { revision: 4, state: "editable" },
      });
      renderSchedule();
      await loaded();
      const editLink = main().getByRole("link", {
        name: "Chỉnh sửa lịch trình",
      });
      expect(editLink).toHaveAttribute("href", `/schedules/${scheduleId}/edit`);
    });

    it("renders read-only with past-date explanation when sharedEdit.state is tripDatePast", async () => {
      serveSession("member");
      serveSchedule({
        ...scheduleDetail(),
        revision: 2,
        mode: "manual",
        sharedEdit: { revision: 2, state: "tripDatePast" },
      });
      renderSchedule();
      await loaded();
      expect(
        main().queryByRole("link", { name: "Chỉnh sửa lịch trình" }),
      ).toBeNull();
      expect(
        screen.getByText(
          "Ngày bắt đầu chuyến đi đã qua nên lịch trình chỉ để xem.",
        ),
      ).toBeVisible();
    });

    it("renders read-only with individual-trip explanation for individual schedules", async () => {
      serveSession("member");
      serveSchedule(
        scheduleDetail({
          scope: "individual",
          group: null,
          budgetStatus: null,
        }),
      );
      renderSchedule();
      await loaded();
      expect(
        main().queryByRole("link", { name: "Chỉnh sửa lịch trình" }),
      ).toBeNull();
      expect(
        screen.getByText("Lịch trình cá nhân đã lưu chỉ để xem."),
      ).toBeVisible();
    });

    it("restores the originating Saved group filter when returning from schedule detail", async () => {
      serveSession("member");
      serveSchedule({
        ...scheduleDetail(),
        sharedEdit: { revision: 1, state: "editable" },
      });
      render(
        <MemoryRouter
          initialEntries={[
            {
              pathname: `/schedules/${scheduleId}`,
              state: { returnTo: "/plans?tab=saved&group=g-123" },
            },
          ]}
        >
          <AppProviders>
            <AppRoutes />
          </AppProviders>
        </MemoryRouter>,
      );
      await loaded();
      const backLink = main().getByRole("link", {
        name: "Về Kế hoạch của tôi",
      });
      expect(backLink).toHaveAttribute("href", "/plans?tab=saved&group=g-123");
      const editLink = main().getByRole("link", {
        name: "Chỉnh sửa lịch trình",
      });
      expect(editLink).toHaveAttribute("href", `/schedules/${scheduleId}/edit`);
    });
  });
});
