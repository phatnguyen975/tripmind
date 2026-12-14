import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  plannerSession,
  plannerSessionId,
  problem,
  serveSession,
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const s1 = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
const dec12 = { date: "2026-12-12", opensAtMinute: 480, closesAtMinute: 1260 };

function renderPlanner(path = `/plans/${plannerSessionId}`) {
  localStorage.clear();
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

/** A session with one p001 stop from 09:00 to 10:30 on 2026-12-12. */
function oneStop(
  overrides: PlannerSessionFixture = {},
  startMinute = 540,
  endMinute = 630,
) {
  return plannerSession({
    days: [dec12],
    itinerary: {
      "2026-12-12": [{ stopId: s1, placeId: "p001", startMinute, endMinute }],
    },
    ...overrides,
  });
}

function serveRead(body: ReturnType<typeof plannerSession>) {
  let reads = 0;
  server.use(
    http.get(`${api}/planning-sessions/:id`, () => {
      reads += 1;
      return HttpResponse.json(body);
    }),
  );
  return () => reads;
}

const startField = () => screen.getByLabelText("Giờ bắt đầu");
const durationField = () => screen.getByLabelText("Thời lượng (phút)");
const announcer = () => screen.getByTestId("planner-announcer");

describe("planner", () => {
  it("stores a changed start time once, then restores focus, the status and an announcement", async () => {
    serveSession("member");
    serveRead(oneStop());
    const bodies: unknown[] = [];
    let releaseDraftResponse!: () => void;
    const draftResponseReady = new Promise<void>((resolve) => {
      releaseDraftResponse = resolve;
    });
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
        bodies.push(await request.json());
        await draftResponseReady;
        return HttpResponse.json({
          ...oneStop({ draftRevision: 2 }, 570, 660),
          updatedAt: "2026-12-07T03:05:00Z",
        });
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    expect(screen.getByText("Đã lưu bản nháp lúc 10:00")).toBeVisible();

    startField().focus();
    fireEvent.change(startField(), { target: { value: "09:30" } });
    await user.tab();

    try {
      await waitFor(() => expect(startField()).toBeDisabled());
      expect(durationField()).toBeDisabled();
      expect(screen.getByText("Đang lưu bản nháp…")).toBeVisible();
    } finally {
      releaseDraftResponse();
    }

    await waitFor(() => expect(startField()).toBeEnabled());
    expect(bodies).toEqual([
      {
        draftRevision: 1,
        itinerary: [
          {
            date: "2026-12-12",
            stops: [
              {
                stopId: s1,
                placeId: "p001",
                startMinute: 570,
                endMinute: 660,
                selections: [],
              },
            ],
          },
        ],
      },
    ]);
    expect(startField()).toHaveFocus();
    expect(startField()).toHaveValue("09:30");
    expect(screen.getByText("Kết thúc 11:00")).toBeVisible();
    expect(screen.getByText("Đã lưu bản nháp lúc 10:05")).toBeVisible();
    await waitFor(() =>
      expect(announcer()).toHaveTextContent(
        "Đã đổi giờ của Bảo tàng Chứng tích Chiến tranh.",
      ),
    );
  });

  it("shows the stored times after a reload and sends nothing when a field is left unchanged", async () => {
    serveSession("member");
    serveRead(oneStop({}, 570, 660));
    let puts = 0;
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () => {
        puts += 1;
        return HttpResponse.json(oneStop());
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    expect(startField()).toHaveValue("09:30");
    expect(durationField()).toHaveValue(90);
    expect(screen.getByText("Kết thúc 11:00")).toBeVisible();

    await user.click(startField());
    await user.tab();
    await user.keyboard("{Enter}");
    await user.tab();
    expect(puts).toBe(0);
  });

  it("commits a duration on Enter and ignores the blur that follows", async () => {
    serveSession("member");
    serveRead(oneStop());
    const bodies: { itinerary: { stops: { endMinute: number }[] }[] }[] = [];
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
        bodies.push((await request.json()) as (typeof bodies)[number]);
        return HttpResponse.json(oneStop({ draftRevision: 2 }, 540, 660));
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    await user.clear(durationField());
    await user.type(durationField(), "120{Enter}");
    await user.tab();
    await waitFor(() => expect(durationField()).toHaveValue(120));
    expect(bodies).toHaveLength(1);
    expect(bodies[0]!.itinerary[0]!.stops[0]!.endMinute).toBe(660);
  });

  it("shows the changed-elsewhere alert and loads the latest version", async () => {
    serveSession("member");
    const reads = serveRead(oneStop({ draftRevision: 4 }));
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("planning-revision-stale", 409, {
          currentInputRevision: 1,
          currentDraft: { draftRevision: 5, itinerary: [] },
        }),
      ),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    startField().focus();
    fireEvent.change(startField(), { target: { value: "09:30" } });
    await user.tab();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Kế hoạch đã thay đổi ở nơi khác");
    const load = within(alert).getByRole("button", {
      name: "Tải bản mới nhất",
    });
    await waitFor(() => expect(load).toHaveFocus());
    expect(screen.getByTestId("planner-itinerary")).toHaveAttribute("inert");

    serveRead(oneStop({ draftRevision: 5 }, 600, 690));
    await user.click(load);
    await waitFor(() => expect(startField()).toHaveValue("10:00"));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByTestId("planner-itinerary")).not.toHaveAttribute(
      "inert",
    );
    expect(startField()).toBeEnabled();
    expect(
      screen.getByRole("heading", { name: "Lập lịch trình", level: 1 }),
    ).toHaveFocus();
    expect(reads()).toBe(1);
  });

  it("offers Try again after a failed write and resends the same draft", async () => {
    serveSession("member");
    serveRead(oneStop());
    const bodies: unknown[] = [];
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
        bodies.push(await request.json());
        return bodies.length === 1
          ? problem("internal-error", 500)
          : HttpResponse.json(oneStop({ draftRevision: 2 }, 570, 660));
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    startField().focus();
    fireEvent.change(startField(), { target: { value: "09:30" } });
    await user.tab();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Chưa lưu được thay đổi. Hãy thử lại.");
    const retry = within(alert).getByRole("button", { name: "Thử lại" });
    await waitFor(() => expect(retry).toHaveFocus());
    expect(await screen.findByText("Chưa lưu được thay đổi")).toBeVisible();
    // Leaving the unchanged duration field never resends the failed change.
    durationField().focus();
    await user.tab();
    expect(bodies).toHaveLength(1);
    expect(screen.getByText("Bảo tàng Chứng tích Chiến tranh")).toBeVisible();

    await user.click(retry);
    await waitFor(() =>
      expect(screen.queryByRole("alert")).not.toBeInTheDocument(),
    );
    expect(bodies).toHaveLength(2);
    expect(bodies[1]).toEqual(bodies[0]);
    await waitFor(() => expect(startField()).toHaveFocus());
  });

  it("returns a rejected change to the stored time without resending it", async () => {
    serveSession("member");
    serveRead(oneStop());
    let puts = 0;
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () => {
        puts += 1;
        return problem("invalid-input", 422, {
          errors: [
            {
              pointer: "/itinerary/0/stops/0/endMinute",
              code: "invalid",
              message: "Invalid.",
            },
          ],
        });
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    startField().focus();
    fireEvent.change(startField(), { target: { value: "09:30" } });
    await user.tab();

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Thay đổi này không hợp lệ nên chưa được lưu.",
    );
    await waitFor(() => expect(startField()).toHaveFocus());
    expect(startField()).toHaveValue("09:00");
    await user.tab();
    expect(puts).toBe(1);
  });

  it("reads the session again in the new language and keeps the planner shown", async () => {
    serveSession("member");
    const languages: (string | null)[] = [];
    server.use(
      http.get(`${api}/planning-sessions/:id`, async ({ request }) => {
        languages.push(request.headers.get("Accept-Language"));
        if (languages.length > 1) await delay(50);
        return HttpResponse.json(oneStop());
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });

    await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
    await user.click(screen.getByRole("option", { name: "English" }));

    expect(
      screen.getByRole("heading", { name: /War Remnants Museum/ }),
    ).toBeVisible();
    expect(screen.queryByText("Loading…")).not.toBeInTheDocument();
    expect(
      screen.getByRole("heading", { name: "Plan the schedule", level: 1 }),
    ).toBeVisible();
    expect(screen.getByLabelText("Start time")).toHaveValue("09:00");
    await waitFor(() => expect(languages).toEqual(["vi", "en"]));
  });

  it("returns to sign-in when a write finds the session expired", async () => {
    serveSession("member");
    serveRead(oneStop());
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("invalid-access-token", 401),
      ),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    startField().focus();
    fireEvent.change(startField(), { target: { value: "09:30" } });
    await user.tab();
    expect(
      await screen.findByRole("heading", { name: "Đăng nhập" }),
    ).toBeVisible();
  });

  it("explains an unavailable release while keeping the draft", async () => {
    serveSession("member");
    serveRead(oneStop());
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("places-unavailable", 503),
      ),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    startField().focus();
    fireEvent.change(startField(), { target: { value: "09:30" } });
    await user.tab();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Dữ liệu địa điểm tạm thời không khả dụng",
    );
    expect(screen.getByText("Bảo tàng Chứng tích Chiến tranh")).toBeVisible();
  });

  it("keeps an invalid draft editable and shows stops on a date no longer in the trip", async () => {
    serveSession("member");
    serveRead(
      plannerSession({
        days: [dec12],
        itinerary: {
          "2026-12-12": [
            { stopId: s1, placeId: "p002", startMinute: 660, endMinute: 720 },
          ],
          "2026-12-13": [
            {
              stopId: "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46",
              placeId: "p001",
              startMinute: 540,
              endMinute: 630,
            },
          ],
        },
        violations: [
          {
            code: "openingPeriod",
            message: "Closed at this time.",
            stopId: s1,
          },
        ],
      }),
    );
    renderPlanner();
    const kept = await screen.findByRole("heading", {
      name: /Bảo tàng Lịch sử/,
    });
    expect(
      within(kept.closest("li")!).getByLabelText("Giờ bắt đầu"),
    ).toBeEnabled();

    const outside = screen.getByRole("region", { name: /13\/12/ });
    expect(outside).toHaveTextContent(
      "Ngày này không còn trong chuyến đi. Hãy chuyển hoặc xoá các điểm dừng.",
    );
    expect(
      within(outside).getByRole("heading", { name: /Bảo tàng Chứng tích/ }),
    ).toBeVisible();
    expect(within(outside).getByLabelText("Giờ bắt đầu")).toBeEnabled();
    expect(
      screen.getByRole("region", { name: /12\/12/ }),
    ).not.toHaveTextContent("Ngày này không còn trong chuyến đi");
  });

  it("shows the not-found page for an unknown or another creator's session", async () => {
    serveSession("member");
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        problem("planning-session-not-found", 404),
      ),
    );
    renderPlanner();
    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy kế hoạch" }),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Về Kế hoạch của tôi" }),
    ).toHaveAttribute("href", "/plans");
  });

  it("shows the not-found page for an address that names no session, without a request", async () => {
    serveSession("member");
    const reads = serveRead(oneStop());
    renderPlanner("/plans/not-a-session");
    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy kế hoạch" }),
    ).toBeVisible();
    expect(reads()).toBe(0);
  });

  it("shows the ineligible page when planning is denied", async () => {
    serveSession("member");
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        problem("access-denied", 403),
      ),
    );
    renderPlanner();
    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
  });

  it("opens a saved draft read-only with View schedule", async () => {
    serveSession("member");
    serveRead(oneStop({ state: "saved" }));
    renderPlanner();
    expect(
      await screen.findByRole("heading", { name: "Bản nháp này đã đóng" }),
    ).toBeVisible();
    expect(
      screen.getByText("Lịch trình đã được lưu. Bản nháp không sửa được nữa."),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Xem lịch trình" }),
    ).toHaveAttribute(
      "href",
      "/schedules/9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
    );
    expect(startField()).toBeDisabled();
    expect(durationField()).toBeDisabled();
    expect(screen.queryByText(/Đã lưu bản nháp lúc/)).not.toBeInTheDocument();
  });

  it("opens a cancelled draft read-only without View schedule", async () => {
    serveSession("member");
    serveRead(oneStop({ state: "cancelled" }));
    renderPlanner();
    expect(await screen.findByText("Bản nháp đã bị huỷ.")).toBeVisible();
    expect(
      screen.queryByRole("link", { name: "Xem lịch trình" }),
    ).not.toBeInTheDocument();
    expect(startField()).toBeDisabled();
  });

  it("switches to the read-only view when a write finds the draft closed", async () => {
    serveSession("member");
    serveRead(oneStop());
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("planning-session-closed", 409, {
          state: "saved",
          scheduleId: "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e",
        }),
      ),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: /Bảo tàng Chứng tích/ });
    startField().focus();
    fireEvent.change(startField(), { target: { value: "09:30" } });
    await user.tab();
    expect(
      await screen.findByRole("heading", { name: "Bản nháp này đã đóng" }),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "Xem lịch trình" })).toBeVisible();
    await waitFor(() => expect(startField()).toBeDisabled());
  });
});
